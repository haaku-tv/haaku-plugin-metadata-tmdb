package provider

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// Cast and crew caps. A blockbuster's crew list is thousands of rows and every
// one of them would cross the gRPC boundary on every title read; the host's
// cast strip and crew line show nobody past these, so the cap is the payload's
// bound, not a truncation a page notices.
const (
	maxCast = 20
	maxCrew = 20
)

// aboveTheLine is the crew this plugin reports. TMDB's crew list also holds
// camera, sound and art departments, which no title page renders and whose
// full list would dwarf the cast.
var aboveTheLine = map[string]bool{
	"Directing":  true,
	"Writing":    true,
	"Production": true,
}

// movieAppend is what a film read asks for in one request. external_ids is
// appended so provider_ids can carry the IMDb id without a second call.
const movieAppend = "credits,videos,images,release_dates,external_ids"

// tvAppend is the series equivalent; content_ratings replaces release_dates
// because TMDB keeps series certifications on its own endpoint.
const tvAppend = "credits,videos,images,content_ratings,external_ids"

// GetMetadata answers one work.
func (s *Server) GetMetadata(ctx context.Context, req *pluginv1.GetMetadataRequest) (*pluginv1.GetMetadataResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	series := isSeries(req.GetItemType())
	id, ok, err := s.resolveID(ctx, c, req.GetProviderId(), pluginkitIDs(req.GetProviderIds()), series)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, emptyMessage("GetMetadata")
	}
	lang := tmdbLanguage(req.GetLanguage())

	query := url.Values{"append_to_response": {movieAppend}}
	if series {
		query.Set("append_to_response", tvAppend)
	}
	if lang != "" {
		query.Set("language", lang)
	}

	if series {
		var tv TVDetail
		if err := c.get(ctx, "/tv/"+strconv.Itoa(id), query, &tv); err != nil {
			return nil, grpcError(err)
		}
		genres, err := s.genreNames(ctx, c, true, tv.Genres, tv.GenreIDs, lang)
		if err != nil {
			return nil, err
		}
		return &pluginv1.GetMetadataResponse{Item: tvItem(&tv, req.GetLanguage(), genres)}, nil
	}

	var movie MovieDetail
	if err := c.get(ctx, "/movie/"+strconv.Itoa(id), query, &movie); err != nil {
		return nil, grpcError(err)
	}
	genres, err := s.genreNames(ctx, c, false, movie.Genres, movie.GenreIDs, lang)
	if err != nil {
		return nil, err
	}
	return &pluginv1.GetMetadataResponse{Item: movieItem(&movie, req.GetLanguage(), genres)}, nil
}

// genreNames returns a title's genre names, preferring the names TMDB embeds
// in the detail response. A response that carries ids only (or none at all) is
// resolved through the genre list, which is cached per kind and language.
func (s *Server) genreNames(ctx context.Context, c *Client, series bool, embedded []Genre, ids []int, lang string) ([]string, error) {
	if len(embedded) > 0 {
		names := make([]string, 0, len(embedded))
		for _, genre := range embedded {
			if name := strings.TrimSpace(genre.Name); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			return names, nil
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	kind := mediaType(series)
	key := kind + "|" + lang

	s.genreMu.Lock()
	namesByID, cached := s.genres[key]
	s.genreMu.Unlock()

	if !cached {
		query := url.Values{}
		if lang != "" {
			query.Set("language", lang)
		}
		var list GenreList
		if err := c.get(ctx, "/genre/"+kind+"/list", query, &list); err != nil {
			return nil, grpcError(err)
		}
		namesByID = make(map[int]string, len(list.Genres))
		for _, genre := range list.Genres {
			namesByID[genre.ID] = genre.Name
		}
		s.genreMu.Lock()
		if s.genres == nil {
			s.genres = make(map[string]map[int]string, 2)
		}
		s.genres[key] = namesByID
		s.genreMu.Unlock()
	}

	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := strings.TrimSpace(namesByID[id]); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// movieItem is the film mapping: TMDB's fields to the contract's concepts.
func movieItem(movie *MovieDetail, requested string, genres []string) *pluginv1.MetadataItem {
	ids := externalIDs(movie.ID, movie.ExternalIDs)
	if ids["imdb"] == "" && movie.IMDbID != "" {
		ids["imdb"] = movie.IMDbID
	}
	videos := videoRecords(movie.Videos)
	return &pluginv1.MetadataItem{
		ProviderId:       strconv.Itoa(movie.ID),
		ItemType:         "movie",
		Title:            movie.Title,
		OriginalTitle:    movie.OriginalTitle,
		Year:             int32(yearOf(movie.ReleaseDate)),
		Overview:         movie.Overview,
		Genres:           genres,
		ProviderIds:      providerIDStruct(ids),
		Ratings:          ratingsStruct(movie.VoteAverage),
		Metadata:         metadataStruct(movie.VoteCount, movie.Popularity, trailerKey(videos)),
		SortTitle:        movie.Title,
		Tagline:          movie.Tagline,
		Runtime:          int32(movie.Runtime),
		Studios:          companyNames(movie.ProductionCompanies),
		Countries:        countryCodes(movie.ProductionCountries, movie.OriginCountry),
		OriginalLanguage: movie.OriginalLanguage,
		ContentRating:    movieContentRating(movie.ReleaseDates, requested),
		PosterPath:       movie.PosterPath,
		BackdropPath:     movie.BackdropPath,
		LogoPath:         preferredLogo(movie.Images, requested),
		ReleaseDate:      movie.ReleaseDate,
		Status:           normalizeStatus(movie.Status),
		People:           personRecords(movie.Credits, movie.AggregateCredits, nil),
		Videos:           videos,
		TitleAliases:     titleAliases(movie.Title, movie.OriginalTitle, movie.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		TitleIsFallback:  titleIsFallback(requested, movie.OriginalLanguage, movie.Title, movie.OriginalTitle),
		OverviewLanguage: baseLanguage(requested),
	}
}

// tvItem is the series mapping. Networks are the series' broadcasters;
// production companies are not the same idea and are not reported as studios.
func tvItem(tv *TVDetail, requested string, genres []string) *pluginv1.MetadataItem {
	ids := externalIDs(tv.ID, tv.ExternalIDs)
	videos := videoRecords(tv.Videos)
	return &pluginv1.MetadataItem{
		ProviderId:       strconv.Itoa(tv.ID),
		ItemType:         "series",
		Title:            tv.Name,
		OriginalTitle:    tv.OriginalName,
		Year:             int32(yearOf(tv.FirstAirDate)),
		Overview:         tv.Overview,
		Genres:           genres,
		ProviderIds:      providerIDStruct(ids),
		Ratings:          ratingsStruct(tv.VoteAverage),
		Metadata:         metadataStruct(tv.VoteCount, tv.Popularity, trailerKey(videos)),
		SortTitle:        tv.Name,
		Tagline:          tv.Tagline,
		Networks:         networkNames(tv.Networks),
		Countries:        countryCodes(tv.ProductionCountries, tv.OriginCountry),
		OriginalLanguage: tv.OriginalLanguage,
		ContentRating:    tvContentRating(tv.ContentRatings, requested),
		PosterPath:       tv.PosterPath,
		BackdropPath:     tv.BackdropPath,
		LogoPath:         preferredLogo(tv.Images, requested),
		SeasonCount:      int32(tv.NumberOfSeasons),
		FirstAirDate:     tv.FirstAirDate,
		LastAirDate:      tv.LastAirDate,
		Status:           normalizeStatus(tv.Status),
		People:           personRecords(tv.Credits, tv.AggregateCredits, tv.CreatedBy),
		Videos:           videos,
		TitleAliases:     titleAliases(tv.Name, tv.OriginalName, tv.OriginalLanguage),
		TitleLanguage:    titleLanguage(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		TitleIsFallback:  titleIsFallback(requested, tv.OriginalLanguage, tv.Name, tv.OriginalName),
		OverviewLanguage: baseLanguage(requested),
	}
}

// personRecords builds the credit list. Cast keep TMDB's billing order; crew
// are limited to the departments a title page names and carry job and
// department so the host can group them. A series' creators are credited on the
// show rather than in its credits and are added once, unless an existing crew
// row is the same person.
func personRecords(credits *Credits, aggregates *AggregateCredits, creators []Creator) []*pluginv1.PersonRecord {
	var out []*pluginv1.PersonRecord
	seen := make(map[string]bool)
	creditedIDs := make(map[string]bool)

	add := func(record *pluginv1.PersonRecord) bool {
		if len(out) >= maxCast+maxCrew {
			return false
		}
		key := record.GetTmdbId() + "|" + record.GetKind() + "|" + record.GetJob()
		if seen[key] {
			return false
		}
		seen[key] = true
		creditedIDs[record.GetTmdbId()] = true
		out = append(out, record)
		return true
	}

	switch {
	case credits != nil && (len(credits.Cast) > 0 || len(credits.Crew) > 0):
		for i, member := range credits.Cast {
			if i >= maxCast {
				break
			}
			add(&pluginv1.PersonRecord{
				Name:      member.Name,
				Kind:      "cast",
				Character: member.Character,
				SortOrder: int32(member.Order),
				TmdbId:    strconv.Itoa(member.ID),
				PhotoPath: member.ProfilePath,
			})
		}
		crew := 0
		for _, member := range credits.Crew {
			if !aboveTheLine[member.Department] || crew >= maxCrew {
				continue
			}
			if add(&pluginv1.PersonRecord{
				Name:       member.Name,
				Kind:       "crew",
				SortOrder:  int32(len(out)),
				TmdbId:     strconv.Itoa(member.ID),
				PhotoPath:  member.ProfilePath,
				Job:        member.Job,
				Department: member.Department,
			}) {
				crew++
			}
		}
	case aggregates != nil:
		// A series' aggregate_credits is one row per person: the character
		// and job live inside roles/jobs instead of on the row.
		for i, member := range aggregates.Cast {
			if i >= maxCast {
				break
			}
			character := ""
			if len(member.Roles) > 0 {
				character = member.Roles[0].Character
			}
			add(&pluginv1.PersonRecord{
				Name:      member.Name,
				Kind:      "cast",
				Character: character,
				SortOrder: int32(i),
				TmdbId:    strconv.Itoa(member.ID),
				PhotoPath: member.ProfilePath,
			})
		}
		crew := 0
		for _, member := range aggregates.Crew {
			if !aboveTheLine[member.Department] || crew >= maxCrew {
				continue
			}
			job := ""
			if len(member.Jobs) > 0 {
				job = member.Jobs[0].Job
			}
			if add(&pluginv1.PersonRecord{
				Name:       member.Name,
				Kind:       "crew",
				SortOrder:  int32(len(out)),
				TmdbId:     strconv.Itoa(member.ID),
				PhotoPath:  member.ProfilePath,
				Job:        job,
				Department: member.Department,
			}) {
				crew++
			}
		}
	}

	for _, creator := range creators {
		name := strings.TrimSpace(creator.Name)
		if name == "" || creditedIDs[strconv.Itoa(creator.ID)] {
			continue
		}
		add(&pluginv1.PersonRecord{
			Name:       name,
			Kind:       "crew",
			SortOrder:  int32(len(out)),
			TmdbId:     strconv.Itoa(creator.ID),
			PhotoPath:  creator.ProfilePath,
			Job:        "Creator",
			Department: "Production",
		})
	}
	return out
}

// videoRecords maps TMDB videos and orders them so the trailer a host picks
// first is the official YouTube one.
func videoRecords(videos *Videos) []*pluginv1.VideoRecord {
	if videos == nil || len(videos.Results) == 0 {
		return nil
	}
	out := make([]*pluginv1.VideoRecord, 0, len(videos.Results))
	for _, video := range videos.Results {
		if video.Key == "" || video.Site == "" {
			continue
		}
		out = append(out, &pluginv1.VideoRecord{
			ProviderKey: video.ID,
			Kind:        videoKind(video.Type),
			Site:        strings.ToLower(video.Site),
			SiteKey:     video.Key,
			Name:        video.Name,
			Language:    video.ISO639,
			IsOfficial:  video.Official,
			SizeHint:    int32(video.Size),
			PublishedAt: video.PublishedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return videoRank(out[i]) < videoRank(out[j]) })
	return out
}

// videoRank sorts playable trailers first: an official YouTube trailer, then
// any YouTube trailer, then teasers, then everything else.
func videoRank(video *pluginv1.VideoRecord) int {
	if video.GetSite() != "youtube" {
		return 3
	}
	switch video.GetKind() {
	case "trailer":
		if video.GetIsOfficial() {
			return 0
		}
		return 1
	case "teaser":
		return 2
	}
	return 3
}
