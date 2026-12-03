package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// Search answers title candidates. An id the caller already holds (tmdb, imdb
// or tvdb) is looked up directly, because a title query cannot do better than
// the id the host already trusts.
func (s *Server) Search(ctx context.Context, req *pluginv1.SearchMetadataRequest) (*pluginv1.SearchMetadataResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	ids := pluginkitIDs(req.GetProviderIds())
	series := isSeries(req.GetItemType())
	lang := tmdbLanguage(req.GetLanguage())

	if raw := strings.TrimSpace(ids["tmdb"]); raw != "" {
		id, _, err := numericID(raw)
		if err != nil {
			return nil, err
		}
		return s.searchByID(ctx, c, id, series, req.GetLanguage(), lang)
	}
	// An external id answers the search by itself: /find returns the same
	// title, year, artwork and score a detail read would, in one request.
	for _, source := range []struct{ key, source string }{{"imdb", "imdb_id"}, {"tvdb", "tvdb_id"}} {
		if external := strings.TrimSpace(ids[source.key]); external != "" {
			return s.searchByExternalID(ctx, c, external, source.source, series, strings.TrimSpace(req.GetItemType()) == "", req.GetLanguage())
		}
	}

	queryText := strings.TrimSpace(req.GetQuery())
	if queryText == "" {
		// No id and no title is an empty answer, not an error: the host asked
		// about nothing and a failure would be a page that degrades over it.
		return &pluginv1.SearchMetadataResponse{}, nil
	}

	query := url.Values{"query": {queryText}}
	if lang != "" {
		query.Set("language", lang)
	}

	switch {
	case strings.TrimSpace(req.GetItemType()) == "":
		var page Page[MultiResult]
		if err := c.get(ctx, "/search/multi", query, &page); err != nil {
			return nil, grpcError(err)
		}
		results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
		for _, result := range page.Results {
			// A multi search also returns people; a title search must not.
			if result.MediaType != "movie" && result.MediaType != "tv" {
				continue
			}
			results = append(results, searchResultFromMulti(result, req.GetLanguage()))
		}
		return &pluginv1.SearchMetadataResponse{Results: results}, nil

	case series:
		if year := req.GetYear(); year > 0 {
			query.Set("first_air_date_year", strconv.Itoa(int(year)))
		}
		var page Page[TVResult]
		if err := c.get(ctx, "/search/tv", query, &page); err != nil {
			return nil, grpcError(err)
		}
		results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
		for _, result := range page.Results {
			results = append(results, searchResultFromTV(result, req.GetLanguage()))
		}
		return &pluginv1.SearchMetadataResponse{Results: results}, nil

	default:
		if year := req.GetYear(); year > 0 {
			query.Set("year", strconv.Itoa(int(year)))
		}
		var page Page[MovieResult]
		if err := c.get(ctx, "/search/movie", query, &page); err != nil {
			return nil, grpcError(err)
		}
		results := make([]*pluginv1.ProviderSearchResult, 0, len(page.Results))
		for _, result := range page.Results {
			results = append(results, searchResultFromMovie(result, req.GetLanguage()))
		}
		return &pluginv1.SearchMetadataResponse{Results: results}, nil
	}
}

// searchByExternalID answers a search from /find. When the caller named no item
// type it gets both media types the id resolves to, because the host is
// deciding which one it holds.
func (s *Server) searchByExternalID(ctx context.Context, c *Client, external, source string, series, all bool, requested string) (*pluginv1.SearchMetadataResponse, error) {
	query := url.Values{"external_source": {source}}
	var found FindResult
	if err := c.get(ctx, "/find/"+url.PathEscape(external), query, &found); err != nil {
		return nil, grpcError(err)
	}
	results := make([]*pluginv1.ProviderSearchResult, 0, len(found.MovieResults)+len(found.TVResults))
	if !series || all {
		for _, movie := range found.MovieResults {
			results = append(results, searchResultFromMovie(movie, requested))
		}
	}
	if series || all {
		for _, tv := range found.TVResults {
			results = append(results, searchResultFromTV(tv, requested))
		}
	}
	return &pluginv1.SearchMetadataResponse{Results: results}, nil
}

// searchByID answers an id lookup through the search surface: one title read,
// with external ids appended so the result carries the IMDb id too.
func (s *Server) searchByID(ctx context.Context, c *Client, id int, series bool, requested, lang string) (*pluginv1.SearchMetadataResponse, error) {
	query := url.Values{"append_to_response": {"external_ids"}}
	if lang != "" {
		query.Set("language", lang)
	}
	if series {
		var tv TVDetail
		if err := c.get(ctx, "/tv/"+strconv.Itoa(id), query, &tv); err != nil {
			return nil, grpcError(err)
		}
		return &pluginv1.SearchMetadataResponse{Results: []*pluginv1.ProviderSearchResult{searchResultFromTVDetail(&tv, requested)}}, nil
	}
	var movie MovieDetail
	if err := c.get(ctx, "/movie/"+strconv.Itoa(id), query, &movie); err != nil {
		return nil, grpcError(err)
	}
	return &pluginv1.SearchMetadataResponse{Results: []*pluginv1.ProviderSearchResult{searchResultFromMovieDetail(&movie, requested)}}, nil
}

// GetPersonDetail answers one person. The contract has no filmography field,
// so this is the biography and portrait a person page needs.
func (s *Server) GetPersonDetail(ctx context.Context, req *pluginv1.GetPersonDetailRequest) (*pluginv1.GetPersonDetailResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	id, ok, err := s.resolvePersonID(ctx, c, pluginkitIDs(req.GetProviderIds()))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, emptyMessage("GetPersonDetail")
	}

	query := url.Values{"append_to_response": {"external_ids"}}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}
	var person Person
	if err := c.get(ctx, "/person/"+strconv.Itoa(id), query, &person); err != nil {
		return nil, grpcError(err)
	}

	ids := externalIDs(person.ID, person.ExternalIDs)
	return &pluginv1.GetPersonDetailResponse{Person: &pluginv1.PersonDetailRecord{
		Name:               person.Name,
		SortName:           person.Name,
		Bio:                person.Biography,
		BirthDate:          person.Birthday,
		DeathDate:          person.Deathday,
		Birthplace:         person.PlaceOfBirth,
		Homepage:           person.Homepage,
		PhotoPath:          person.ProfilePath,
		ProviderIds:        providerIDStruct(ids),
		Gender:             strconv.Itoa(person.Gender),
		KnownForDepartment: person.KnownForDepartment,
	}}, nil
}

// searchResultFromMovie maps a film in a list or search answer.
func searchResultFromMovie(movie MovieResult, requested string) *pluginv1.ProviderSearchResult {
	return &pluginv1.ProviderSearchResult{
		ProviderId:       strconv.Itoa(movie.ID),
		ItemType:         "movie",
		Title:            movie.Title,
		OriginalTitle:    movie.OriginalTitle,
		Year:             int32(yearOf(movie.ReleaseDate)),
		Overview:         movie.Overview,
		ProviderIds:      providerIDStruct(map[string]string{"tmdb": strconv.Itoa(movie.ID)}),
		ImagePath:        movie.PosterPath,
		TitleAliases:     titleAliases(movie.Title, movie.OriginalTitle, movie.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		TitleIsFallback:  titleIsFallback(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		OriginalLanguage: movie.OriginalLanguage,
		Rating:           movie.VoteAverage,
		VoteCount:        int32(movie.VoteCount),
		Popularity:       movie.Popularity,
	}
}

// searchResultFromTV maps a series in a list or search answer.
func searchResultFromTV(tv TVResult, requested string) *pluginv1.ProviderSearchResult {
	return &pluginv1.ProviderSearchResult{
		ProviderId:       strconv.Itoa(tv.ID),
		ItemType:         "series",
		Title:            tv.Name,
		OriginalTitle:    tv.OriginalName,
		Year:             int32(yearOf(tv.FirstAirDate)),
		Overview:         tv.Overview,
		ProviderIds:      providerIDStruct(map[string]string{"tmdb": strconv.Itoa(tv.ID)}),
		ImagePath:        tv.PosterPath,
		TitleAliases:     titleAliases(tv.Name, tv.OriginalName, tv.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		TitleIsFallback:  titleIsFallback(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		OriginalLanguage: tv.OriginalLanguage,
		Rating:           tv.VoteAverage,
		VoteCount:        int32(tv.VoteCount),
		Popularity:       tv.Popularity,
	}
}

// searchResultFromMulti maps a /search/multi or /trending row, whose names and
// dates live in either the film or the series fields depending on media_type.
func searchResultFromMulti(result MultiResult, requested string) *pluginv1.ProviderSearchResult {
	series := result.MediaType == "tv"
	title, original, date := result.Title, result.OriginalTitle, result.ReleaseDate
	if series {
		title, original, date = result.Name, result.OriginalName, result.FirstAirDate
	}
	return &pluginv1.ProviderSearchResult{
		ProviderId:       strconv.Itoa(result.ID),
		ItemType:         itemTypeLabel(series),
		Title:            title,
		OriginalTitle:    original,
		Year:             int32(yearOf(date)),
		Overview:         result.Overview,
		ProviderIds:      providerIDStruct(map[string]string{"tmdb": strconv.Itoa(result.ID)}),
		ImagePath:        result.PosterPath,
		TitleAliases:     titleAliases(title, original, result.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, result.OriginalLanguage, title, original),
		TitleIsFallback:  titleIsFallback(requested, result.OriginalLanguage, title, original),
		OriginalLanguage: result.OriginalLanguage,
		Rating:           result.VoteAverage,
		VoteCount:        int32(result.VoteCount),
		Popularity:       result.Popularity,
	}
}

// searchResultFromMovieDetail is the same shape from a full detail response,
// which is how an id lookup answers.
func searchResultFromMovieDetail(movie *MovieDetail, requested string) *pluginv1.ProviderSearchResult {
	ids := externalIDs(movie.ID, movie.ExternalIDs)
	if ids["imdb"] == "" && movie.IMDbID != "" {
		ids["imdb"] = movie.IMDbID
	}
	return &pluginv1.ProviderSearchResult{
		ProviderId:       strconv.Itoa(movie.ID),
		ItemType:         "movie",
		Title:            movie.Title,
		OriginalTitle:    movie.OriginalTitle,
		Year:             int32(yearOf(movie.ReleaseDate)),
		Overview:         movie.Overview,
		ProviderIds:      providerIDStruct(ids),
		ImagePath:        movie.PosterPath,
		TitleAliases:     titleAliases(movie.Title, movie.OriginalTitle, movie.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		TitleIsFallback:  titleIsFallback(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		OriginalLanguage: movie.OriginalLanguage,
		Rating:           movie.VoteAverage,
		VoteCount:        int32(movie.VoteCount),
		Popularity:       movie.Popularity,
	}
}

func searchResultFromTVDetail(tv *TVDetail, requested string) *pluginv1.ProviderSearchResult {
	ids := externalIDs(tv.ID, tv.ExternalIDs)
	return &pluginv1.ProviderSearchResult{
		ProviderId:       strconv.Itoa(tv.ID),
		ItemType:         "series",
		Title:            tv.Name,
		OriginalTitle:    tv.OriginalName,
		Year:             int32(yearOf(tv.FirstAirDate)),
		Overview:         tv.Overview,
		ProviderIds:      providerIDStruct(ids),
		ImagePath:        tv.PosterPath,
		TitleAliases:     titleAliases(tv.Name, tv.OriginalName, tv.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		TitleIsFallback:  titleIsFallback(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		OriginalLanguage: tv.OriginalLanguage,
		Rating:           tv.VoteAverage,
		VoteCount:        int32(tv.VoteCount),
		Popularity:       tv.Popularity,
	}
}
