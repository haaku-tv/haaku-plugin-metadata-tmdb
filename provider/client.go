package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is api.themoviedb.org v3. Tests point a client at an
	// httptest server instead; nothing else changes.
	DefaultBaseURL = "https://api.themoviedb.org/3"

	// requestTimeout bounds one provider call. A host read is on a page-load
	// path, so a hung TMDB must surface as a degraded page within seconds, not
	// as a request that never returns.
	requestTimeout = 10 * time.Second

	// maxBodyBytes is far past any real answer (a 20-episode season is well
	// under a megabyte) and still bounds a runaway response.
	maxBodyBytes = 16 << 20

	// maxErrorBytes bounds the error body we read to quote a status message.
	maxErrorBytes = 1 << 20

	// maxRetryAfter caps a server-supplied Retry-After. TMDB sends seconds;
	// a host request must not wait a minute because the provider said so.
	maxRetryAfter = 5 * time.Second

	// defaultBackoff is the first retry delay when the provider names none.
	defaultBackoff = 100 * time.Millisecond
)

// APIError is a non-2xx answer from TMDB. It carries the HTTP status so a
// caller can tell "no such title" (404) from "the key is wrong" (401) from
// "the provider is down" (5xx) without parsing a message. Message and Path are
// already redacted; the type never holds the key.
type APIError struct {
	Status  int
	Message string
	Path    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("tmdb: HTTP %d on %s: %s", e.Status, e.Path, e.Message)
	}
	return fmt.Sprintf("tmdb: HTTP %d on %s", e.Status, e.Path)
}

// redactedError keeps a transport error's cause reachable (errors.Is still
// finds context.Canceled) while its text carries no credential. net/http
// reports a failed request with the full URL, and a URL can hold a key.
type redactedError struct {
	err error
	msg string
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// Client is a TMDB v3 client. It authenticates with a bearer token, retries
// once on a rate limit or a server error, and redacts the key from every error
// it returns.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
	// backoff is the first retry delay; tests shrink it so a retry does not
	// cost a test run a second.
	backoff time.Duration
}

// NewClient builds a client for baseURL (DefaultBaseURL when empty) that
// authenticates as apiKey.
func NewClient(baseURL, apiKey string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: requestTimeout},
		backoff: defaultBackoff,
	}
}

// APIKey is the configured credential, for a caller that needs to know whether
// the plugin is configured without reading the field.
func (c *Client) APIKey() string { return c.apiKey }

// Check probes /configuration and returns its HTTP status. It is the whole of
// CheckConfiguration: one keyed request that answers "does this credential
// work" without touching a title.
func (c *Client) Check(ctx context.Context) (int, error) {
	var cfg Configuration
	if err := c.get(ctx, "/configuration", nil, &cfg); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			return apiErr.Status, err
		}
		return 0, err
	}
	return http.StatusOK, nil
}

// get performs one logical GET: one retry on 429 or 5xx, then decode into dst.
// A second attempt happens only when the first could plausibly succeed later,
// so a typo'd id costs one request.
func (c *Client) get(ctx context.Context, path string, query url.Values, dst any) error {
	requestURL := c.baseURL + path
	if len(query) > 0 {
		requestURL += "?" + query.Encode()
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err != nil {
			return &redactedError{err: err, msg: "tmdb: build request: " + c.redact(err.Error())}
		}
		req.Header.Set("Accept", "application/json")
		if c.apiKey != "" {
			// v3 keys and v4 read tokens are both accepted as a bearer token;
			// the key never goes in the URL, so it cannot land in a proxy log
			// or a *url.Error.
			req.Header.Set("Authorization", "Bearer "+c.apiKey)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return &redactedError{err: err, msg: "tmdb: request failed: " + c.redact(err.Error())}
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		resp.Body.Close()
		if readErr != nil {
			return &redactedError{err: readErr, msg: "tmdb: read response: " + c.redact(readErr.Error())}
		}

		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if retryable && attempt == 0 {
			wait := c.retryDelay(resp)
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		if resp.StatusCode >= 400 {
			return c.statusError(resp.StatusCode, requestURL, body)
		}
		if err := json.Unmarshal(body, dst); err != nil {
			return fmt.Errorf("tmdb: decode %s: %w", c.redact(requestURL), err)
		}
		return nil
	}
}

// retryDelay honours Retry-After when the provider sends a sane number of
// seconds, and otherwise backs off briefly. A value of 0 means "retry now",
// which is what a test's fake provider says.
func (c *Client) retryDelay(resp *http.Response) time.Duration {
	if raw := resp.Header.Get("Retry-After"); raw != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && secs >= 0 {
			wait := time.Duration(secs) * time.Second
			if wait > maxRetryAfter {
				return maxRetryAfter
			}
			return wait
		}
	}
	return c.backoff
}

// statusError turns a non-2xx answer into an *APIError, quoting TMDB's own
// status_message when it sent one. The body is provider text and may repeat
// the key (TMDB's 401 does), so it is redacted before it becomes an error.
func (c *Client) statusError(statusCode int, requestURL string, body []byte) error {
	var apiErr struct {
		StatusMessage string `json:"status_message"`
	}
	message := ""
	if err := json.Unmarshal(body, &apiErr); err == nil {
		message = strings.TrimSpace(apiErr.StatusMessage)
	}
	if message == "" {
		message = http.StatusText(statusCode)
	}
	return &APIError{
		Status:  statusCode,
		Message: c.redact(message),
		Path:    c.redact(requestURL),
	}
}

func (c *Client) redact(text string) string { return Redact(c.apiKey, text) }

// Redact removes key from text, both raw and query-escaped, so an error or a
// URL can be logged. It is deliberately blunt: a credential in a log line is
// a credential leaked, and false positives cost a diagnosis, not a secret.
func Redact(key, text string) string {
	if key == "" {
		return text
	}
	masked := strings.ReplaceAll(text, key, "REDACTED")
	if escaped := url.QueryEscape(key); escaped != key {
		masked = strings.ReplaceAll(masked, escaped, "REDACTED")
	}
	return masked
}
