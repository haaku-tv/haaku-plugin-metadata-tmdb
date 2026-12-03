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

// GetList answers every provider-backed rail. The kind is an open string: a
// host that invents one gets InvalidArgument, and a plugin that learns a new
// one does not need a contract change.
func (s *Server) GetList(ctx context.Context, req *pluginv1.GetListRequest) (*pluginv1.GetListResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	series := isSeries(req.GetItemType())
	media := mediaType(series)

	page := req.GetPage()
	if page < 1 {
		page = 1
	}
	query := url.Values{"page": {strconv.Itoa(int(page))}}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}

	switch kind := strings.ToLower(strings.TrimSpace(req.GetKind())); kind {
	case "now_playing", "upcoming":
		if series {
			return nil, status.Errorf(codes.InvalidArgument, "tmdb: %s is a film rail", kind)
		}
		return s.movieList(ctx, c, "/movie/"+kind, query)

	case "on_the_air":
		if !series {
			return nil, status.Error(codes.InvalidArgument, "tmdb: on_the_air is a series rail")
		}
		return s.tvList(ctx, c, "/tv/on_the_air", query)

	case "popular", "top_rated":
		if series {
			return s.tvList(ctx, c, "/tv/"+kind, query)
		}
		return s.movieList(ctx, c, "/movie/"+kind, query)

	case "trending":
		// The window is a property of the rail, not a separate kind, so a host
		// asks for "trending" and names the window in sort.
		window := "week"
		if strings.EqualFold(strings.TrimSpace(req.GetSort()), "day") {
			window = "day"
		}
		trendingMedia := media
		if strings.TrimSpace(req.GetItemType()) == "" {
			trendingMedia = "all"
		}
		return s.multiList(ctx, c, "/trending/"+trendingMedia+"/"+window, query)

	case "discover":
		if genres := cleanGenres(req.GetGenreIds()); len(genres) > 0 {
			query.Set("with_genres", strings.Join(genres, ","))
		}
		if year := req.GetYear(); year > 0 {
			if series {
				query.Set("first_air_date_year", strconv.Itoa(int(year)))
			} else {
				query.Set("primary_release_year", strconv.Itoa(int(year)))
			}
		}
		query.Set("sort_by", discoverSort(series, req.GetSort()))
		if from := strings.TrimSpace(req.GetFromDate()); from != "" {
			query.Set(discoverDateField(series, "gte"), from)
		}
		if to := strings.TrimSpace(req.GetToDate()); to != "" {
			query.Set(discoverDateField(series, "lte"), to)
		}
		if series {
			return s.tvList(ctx, c, "/discover/tv", query)
		}
		return s.movieList(ctx, c, "/discover/movie", query)

	case "credits":
		// The works one person is credited on. It is a rail because the host
		// asks for it by kind; see creditsList.
		return s.creditsList(ctx, c, req)

	case "collection":
		id, ok, err := s.resolveID(ctx, c, req.GetProviderId(), pluginkitIDs(req.GetProviderIds()), false)
		if err != nil {
			return nil, err
		}
		if !ok {
			return &pluginv1.GetListResponse{}, nil
		}
		var collection CollectionResult
		collectionQuery := url.Values{}
		if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
			collectionQuery.Set("language", lang)
		}
		if err := c.get(ctx, "/collection/"+strconv.Itoa(id), collectionQuery, &collection); err != nil {
			return nil, grpcError(err)
		}
		// A collection is TMDB's own answer of 10–30 films, not a page: the
		// host gets the whole franchise in one response.
		results := make([]*pluginv1.ProviderSearchResult, 0, len(collection.Parts))
		for _, part := range collection.Parts {
			results = append(results, searchResultFromMovie(part, req.GetLanguage()))
		}
		return &pluginv1.GetListResponse{
			Results:      results,
			Page:         1,
			TotalPages:   1,
			TotalResults: int32(len(results)),
		}, nil

	case "similar", "recommendations":
		id, ok, err := s.resolveID(ctx, c, req.GetProviderId(), pluginkitIDs(req.GetProviderIds()), series)
		if err != nil {
			return nil, err
		}
		if !ok {
			return &pluginv1.GetListResponse{}, nil
		}
		path := "/" + media + "/" + strconv.Itoa(id) + "/" + kind
		if series {
			return s.tvList(ctx, c, path, query)
		}
		return s.movieList(ctx, c, path, query)
	}
	return nil, status.Errorf(codes.InvalidArgument, "tmdb: unknown rail %q", req.GetKind())
}

// movieList decodes a paginated film answer.
func (s *Server) movieList(ctx context.Context, c *Client, path string, query url.Values) (*pluginv1.GetListResponse, error) {
	var page Page[MovieResult]
	if err := c.get(ctx, path, query, &page); err != nil {
		return nil, grpcError(err)
	}
	results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
	for _, result := range page.Results {
		results = append(results, searchResultFromMovie(result, ""))
	}
	return listResponse(results, page), nil
}

// tvList decodes a paginated series answer.
func (s *Server) tvList(ctx context.Context, c *Client, path string, query url.Values) (*pluginv1.GetListResponse, error) {
	var page Page[TVResult]
	if err := c.get(ctx, path, query, &page); err != nil {
		return nil, grpcError(err)
	}
	results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
	for _, result := range page.Results {
		results = append(results, searchResultFromTV(result, ""))
	}
	return listResponse(results, page), nil
}

// multiList decodes a paginated mixed answer (trending), dropping rows that
// are neither a film nor a series.
func (s *Server) multiList(ctx context.Context, c *Client, path string, query url.Values) (*pluginv1.GetListResponse, error) {
	var page Page[MultiResult]
	if err := c.get(ctx, path, query, &page); err != nil {
		return nil, grpcError(err)
	}
	results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
	for _, result := range page.Results {
		if result.MediaType != "movie" && result.MediaType != "tv" {
			continue
		}
		results = append(results, searchResultFromMulti(result, ""))
	}
	return listResponse(results, page), nil
}

func listResponse[T any](results []*pluginv1.ProviderSearchResult, page Page[T]) *pluginv1.GetListResponse {
	return &pluginv1.GetListResponse{
		Results:      results,
		Page:         int32(page.Page),
		TotalPages:   int32(page.TotalPages),
		TotalResults: int32(page.TotalResults),
	}
}

// cleanGenres drops empty ids so a rail with no filter does not send
// with_genres=.
func cleanGenres(genres []string) []string {
	out := make([]string, 0, len(genres))
	for _, genre := range genres {
		if genre = strings.TrimSpace(genre); genre != "" {
			out = append(out, genre)
		}
	}
	return out
}

// discoverSort maps the contract's ordering words onto TMDB's sort_by. A
// series has no release_date or title, so it sorts on its first-air date and
// name instead.
func discoverSort(series bool, sort string) string {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "rating":
		return "vote_average.desc"
	case "release_date":
		if series {
			return "first_air_date.desc"
		}
		return "release_date.desc"
	case "title":
		if series {
			return "name.asc"
		}
		return "title.asc"
	}
	return "popularity.desc"
}

func discoverDateField(series bool, bound string) string {
	field := "primary_release_date"
	if series {
		field = "first_air_date"
	}
	return field + "." + bound
}
