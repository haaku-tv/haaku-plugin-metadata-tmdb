package provider

// This package is haaku's TMDB metadata provider. It maps api.themoviedb.org
// v3 onto haaku's metadata_provider.v1 contract: search, one title, seasons,
// episodes, artwork, people, rails and watch providers.
//
// Two rules shape it. First, artwork travels as TMDB image PATHS; URLs are
// built only in ResolveImageURL, so a CDN or size change is a plugin release
// and not a host one. Second, the API key arrives from the host's Configure
// call and never from the environment: a plugin that reads a key from env is a
// key in a container spec, a log line and a bug report. Every error this
// package returns is redacted of that key.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"github.com/haaku-tv/haaku-plugin-contract/pluginkit"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server serves metadata_provider.v1 and image_resolver.v1 for TMDB. One
// process serves both capabilities; the config is shared, so a single
// Configure call arms every read.
type Server struct {
	pluginv1.UnimplementedMetadataProviderServer
	pluginv1.UnimplementedImageResolverServer

	cfg *pluginkit.Config
	// baseURL is empty in production (DefaultBaseURL) and a test server in
	// tests. It never carries the key.
	baseURL string

	mu        sync.Mutex
	apiClient *Client

	genreMu sync.Mutex
	// genres caches /genre/{movie,tv}/list per kind and language: the list
	// changes at most a few times a year, and a rail of 20 titles would
	// otherwise spend 20 requests resolving the same four names.
	genres map[string]map[int]string
}

// NewServer builds a server that reads its credential from cfg. cfg is the
// same in-memory Config the lifecycle writes in Configure, so configuring the
// plugin arms the metadata server without another call.
func NewServer(cfg *pluginkit.Config) *Server {
	return &Server{cfg: cfg}
}

// SetBaseURL overrides the TMDB API base URL. Tests point it at an httptest
// server; production leaves it empty.
func (s *Server) SetBaseURL(baseURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.baseURL = baseURL
	s.apiClient = nil
}

// errNotConfigured is FailedPrecondition rather than an empty answer: a
// half-configured plugin returning "no results" looks like a title TMDB does
// not have, and an owner would go looking for the wrong bug.
var errNotConfigured = status.Error(codes.FailedPrecondition, pluginkit.ErrNotConfigured.Error())

// client returns a client for the configured key, rebuilding it when the key
// changes so a reconfigured plugin does not keep using the old credential.
func (s *Server) client() (*Client, error) {
	if s.cfg == nil || !s.cfg.Configured() {
		return nil, errNotConfigured
	}
	key := strings.TrimSpace(s.cfg.Get("api_key"))
	if key == "" {
		return nil, errNotConfigured
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.apiClient == nil || s.apiClient.APIKey() != key {
		s.apiClient = NewClient(s.baseURL, key)
	}
	return s.apiClient, nil
}

// grpcError maps a provider failure onto the status code the host can act on.
// A transport failure is Unavailable, never Internal: the host's job is to
// degrade the page, and an Internal error suggests a bug in the plugin.
func grpcError(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.Status == http.StatusNotFound:
			return status.Error(codes.NotFound, err.Error())
		case apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden:
			return status.Error(codes.Unauthenticated, err.Error())
		case apiErr.Status == http.StatusTooManyRequests:
			return status.Error(codes.ResourceExhausted, err.Error())
		case apiErr.Status >= 500:
			return status.Error(codes.Unavailable, err.Error())
		default:
			return status.Error(codes.Internal, err.Error())
		}
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, err.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, err.Error())
	}
	return status.Error(codes.Unavailable, err.Error())
}

// resolveID returns the TMDB id for a work: the explicit provider_id, else the
// tmdb id in provider_ids, else an IMDb/TVDB id resolved through /find. ok is
// false when the request named nothing to look up, which the caller answers
// with an empty shape rather than a provider request.
func (s *Server) resolveID(ctx context.Context, c *Client, providerID string, ids map[string]string, series bool) (int, bool, error) {
	if raw := strings.TrimSpace(providerID); raw != "" {
		return numericID(raw)
	}
	if raw := strings.TrimSpace(ids["tmdb"]); raw != "" {
		return numericID(raw)
	}
	sources := []struct{ key, source string }{{"imdb", "imdb_id"}, {"tvdb", "tvdb_id"}}
	for _, source := range sources {
		external := strings.TrimSpace(ids[source.key])
		if external == "" {
			continue
		}
		var found FindResult
		query := url.Values{"external_source": {source.source}}
		if err := c.get(ctx, "/find/"+url.PathEscape(external), query, &found); err != nil {
			return 0, false, grpcError(err)
		}
		if series {
			if len(found.TVResults) > 0 {
				return found.TVResults[0].ID, true, nil
			}
			continue
		}
		if len(found.MovieResults) > 0 {
			return found.MovieResults[0].ID, true, nil
		}
	}
	return 0, false, nil
}

// resolvePersonID is the person half of resolveID; a person has no media type
// to disambiguate.
func (s *Server) resolvePersonID(ctx context.Context, c *Client, ids map[string]string) (int, bool, error) {
	if raw := strings.TrimSpace(ids["tmdb"]); raw != "" {
		return numericID(raw)
	}
	if imdb := strings.TrimSpace(ids["imdb"]); imdb != "" {
		var found FindResult
		query := url.Values{"external_source": {"imdb_id"}}
		if err := c.get(ctx, "/find/"+url.PathEscape(imdb), query, &found); err != nil {
			return 0, false, grpcError(err)
		}
		if len(found.PersonResults) > 0 {
			return found.PersonResults[0].ID, true, nil
		}
	}
	return 0, false, nil
}

func numericID(raw string) (int, bool, error) {
	id, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, false, status.Errorf(codes.InvalidArgument, "tmdb: provider id %q is not a positive number", raw)
	}
	return id, true, nil
}

// isSeries maps the contract's item types onto TMDB's media types. The host
// says "series"; TMDB says "tv".
func isSeries(itemType string) bool {
	switch strings.ToLower(strings.TrimSpace(itemType)) {
	case "series", "tv", "show":
		return true
	}
	return false
}

func mediaType(series bool) string {
	if series {
		return "tv"
	}
	return "movie"
}

func itemTypeLabel(series bool) string {
	if series {
		return "series"
	}
	return "movie"
}

// tmdbLanguage normalises a host language tag for TMDB's language parameter.
// An empty tag stays empty so the provider's own default applies; forcing a
// value would make every unlocalised host request ask for en-US.
func tmdbLanguage(lang string) string { return normalizeLanguage(lang) }

// normalizeLanguage turns en_us into en-US: TMDB matches a lowercase language
// and an uppercase region, and rejects some mixed spellings outright.
func normalizeLanguage(lang string) string {
	lang = strings.ReplaceAll(strings.TrimSpace(lang), "_", "-")
	if lang == "" {
		return ""
	}
	parts := strings.Split(lang, "-")
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return ""
		}
		if i == 0 {
			parts[i] = strings.ToLower(part)
			continue
		}
		parts[i] = strings.ToUpper(part)
	}
	return strings.Join(parts, "-")
}

func baseLanguage(lang string) string {
	normalized := normalizeLanguage(lang)
	if head, _, ok := strings.Cut(normalized, "-"); ok {
		return head
	}
	return normalized
}

// languageCountry is the ISO 3166-1 country a certification should come from.
// A regional tag names it directly; a bare "en" means the US because that is
// the certification an English-speaking host expects. Any other bare language
// names no country, and an empty answer is better than a German "16" shown as
// a British rating.
func languageCountry(lang string) string {
	normalized := normalizeLanguage(lang)
	if _, region, ok := strings.Cut(normalized, "-"); ok && len(region) == 2 {
		return strings.ToUpper(region)
	}
	if baseLanguage(lang) == "en" {
		return "US"
	}
	return ""
}

// titleIsFallback reports whether the provider answered with the original
// title because it has no translation for the requested language.
func titleIsFallback(requested, originalLanguage, title, originalTitle string) bool {
	requestedBase := baseLanguage(requested)
	return requestedBase != "" &&
		requestedBase != baseLanguage(originalLanguage) &&
		strings.EqualFold(strings.TrimSpace(title), strings.TrimSpace(originalTitle))
}

func titleLanguage(requested, originalLanguage, title, originalTitle string) string {
	if titleIsFallback(requested, originalLanguage, title, originalTitle) {
		return baseLanguage(originalLanguage)
	}
	return baseLanguage(requested)
}

// yearOf keeps only the year of an ISO date, and 0 for TMDB's empty string.
func yearOf(date string) int {
	date = strings.TrimSpace(date)
	if len(date) < 4 {
		return 0
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0
	}
	return year
}

// imageLanguage carries the requested language, its base, English and
// language-neutral artwork in one request. TMDB otherwise returns only exact
// matches, so a French host would see no poster for a title whose only artwork
// is tagged en.
func imageLanguage(lang string) string {
	requested := normalizeLanguage(lang)
	base := baseLanguage(lang)
	languages := make([]string, 0, 4)
	if requested != "" {
		languages = append(languages, requested)
	}
	if base != "" && base != requested {
		languages = append(languages, base)
	}
	if base != "en" {
		languages = append(languages, "en")
	}
	languages = append(languages, "null")
	return strings.Join(languages, ",")
}

// emptyMessage is the status text for a request that named nothing to look up:
// it is the caller's bug, not the provider's, so it must be visible.
func emptyMessage(what string) error {
	return status.Errorf(codes.NotFound, "tmdb: %s needs a provider id", what)
}
