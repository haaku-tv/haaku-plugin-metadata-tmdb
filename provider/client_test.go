package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderErrorRedactsTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"status_code":7,"status_message":"Invalid API key: `+testKey+`"}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/3", testKey)
	var out MovieDetail
	err := c.get(context.Background(), "/movie/550", nil, &out)
	if err == nil {
		t.Fatal("a 401 was reported as success")
	}
	if strings.Contains(err.Error(), testKey) {
		t.Fatalf("the provider error leaks the key: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "REDACTED") {
		t.Errorf("error %q does not mark the redacted value", err.Error())
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error is %T, want *APIError", err)
	}
	wantEqual(t, "status", apiErr.Status, http.StatusUnauthorized)
}

func TestRedactStripsKeyFromURL(t *testing.T) {
	raw := "https://api.themoviedb.org/3/movie/550?api_key=" + testKey + "&language=en-US"
	got := Redact(testKey, raw)
	if strings.Contains(got, testKey) {
		t.Fatalf("Redact left the key in %q", got)
	}
	if !strings.Contains(got, "language=en-US") {
		t.Errorf("Redact dropped a harmless query parameter: %q", got)
	}
}

func TestRetriesOnceOn429(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"id":550,"title":"Fight Club"}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/3", testKey)
	var out MovieDetail
	if err := c.get(context.Background(), "/movie/550", nil, &out); err != nil {
		t.Fatalf("get: %v", err)
	}
	wantEqual(t, "calls", int(calls), 2)
	wantEqual(t, "title", out.Title, "Fight Club")
}

func TestRetriesOnceOn5xx(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, `{"id":550,"title":"Fight Club"}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/3", testKey)
	var out MovieDetail
	if err := c.get(context.Background(), "/movie/550", nil, &out); err != nil {
		t.Fatalf("get: %v", err)
	}
	wantEqual(t, "calls", int(calls), 2)
}

func TestDoesNotRetryOn404(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"status_code":34,"status_message":"Not found."}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/3", testKey)
	var out MovieDetail
	err := c.get(context.Background(), "/movie/0", nil, &out)
	if err == nil {
		t.Fatal("a 404 was reported as success")
	}
	wantEqual(t, "calls", int(calls), 1)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error is %T, want *APIError", err)
	}
	wantEqual(t, "status", apiErr.Status, http.StatusNotFound)
}

func TestClientTimeout(t *testing.T) {
	c := NewClient(DefaultBaseURL, testKey)
	wantEqual(t, "timeout", c.http.Timeout, 10*time.Second)
}
