package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GetReference answers a provider's own vocabulary: the genre list a filter UI
// renders, the countries it offers, the languages it accepts.
//
// It exists because the host must not hard-code one provider's words. TMDB's
// genre ids are not IMDB's and a second provider's are neither, so the list is
// fetched here and cached by the host, and a UI built from it can only offer
// words the provider will accept.
//
// An unknown kind returns an empty list rather than an error: a host asking for
// a vocabulary this plugin does not keep has asked a question with the honest
// answer "none", and turning that into a failure would make a newer host unable
// to talk to an older plugin.
func (s *Server) GetReference(ctx context.Context, req *pluginv1.GetReferenceRequest) (*pluginv1.GetReferenceResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	kind := strings.ToLower(strings.TrimSpace(req.GetKind()))
	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}

	switch kind {
	case "genres":
		path := "/genre/movie/list"
		if isSeries(req.GetItemType()) {
			path = "/genre/tv/list"
		}
		var body struct {
			Genres []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"genres"`
		}
		if err := c.get(ctx, path, query, &body); err != nil {
			return nil, err
		}
		out := &pluginv1.GetReferenceResponse{Entries: make([]*pluginv1.ReferenceEntry, 0, len(body.Genres))}
		for _, g := range body.Genres {
			out.Entries = append(out.Entries, &pluginv1.ReferenceEntry{
				Id:   strconv.Itoa(g.ID),
				Name: g.Name,
				Kind: "genres",
			})
		}
		return out, nil

	case "watch_providers":
		// The catalogue a watch-now page lists: see watchProviderReference.
		return s.watchProviderReference(ctx, c, req)

	case "countries":
		var body []struct {
			Code string `json:"iso_3166_1"`
			Name string `json:"english_name"`
		}
		if err := c.get(ctx, "/configuration/countries", query, &body); err != nil {
			return nil, err
		}
		out := &pluginv1.GetReferenceResponse{Entries: make([]*pluginv1.ReferenceEntry, 0, len(body))}
		for _, country := range body {
			out.Entries = append(out.Entries, &pluginv1.ReferenceEntry{
				Id:   country.Code,
				Name: country.Name,
				Kind: "countries",
				Code: country.Code,
			})
		}
		return out, nil

	case "languages":
		var body []struct {
			Code    string `json:"iso_639_1"`
			English string `json:"english_name"`
			Native  string `json:"name"`
		}
		if err := c.get(ctx, "/configuration/languages", query, &body); err != nil {
			return nil, err
		}
		out := &pluginv1.GetReferenceResponse{Entries: make([]*pluginv1.ReferenceEntry, 0, len(body))}
		for _, language := range body {
			// The native name is what a picker should show; the English name is
			// the fallback when TMDB has no native one.
			name := language.Native
			if name == "" {
				name = language.English
			}
			out.Entries = append(out.Entries, &pluginv1.ReferenceEntry{
				Id:   language.Code,
				Name: name,
				Kind: "languages",
				Code: language.Code,
			})
		}
		return out, nil

	case "":
		return nil, status.Error(codes.InvalidArgument, "tmdb: reference kind is required")
	default:
		return &pluginv1.GetReferenceResponse{}, nil
	}
}
