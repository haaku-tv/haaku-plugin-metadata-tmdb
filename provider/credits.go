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

// creditsList answers the "credits" rail: the works one person is credited on.
//
// It exists because a person's page is not only their biography. The host asks
// this rail for a person it knows the id of and renders the answer as the
// filmography; without it every person page ended at "no credits", which is the
// difference between a metadata provider and a biography site.
//
// TMDB keeps two lists: `cast` (roles) and `crew` (jobs). Both are works, and the
// host's credit shape is a work plus a media type, so both flatten into the same
// result list — the role itself is not carried, because a rail that answered a
// different shape per entry would need a second contract.
func (s *Server) creditsList(ctx context.Context, c *Client, req *pluginv1.GetListRequest) (*pluginv1.GetListResponse, error) {
	id := strings.TrimSpace(req.GetProviderId())
	if id == "" {
		id = pluginkitIDs(req.GetProviderIds())["tmdb"]
	}
	personID, err := strconv.Atoi(id)
	if err != nil || personID <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "tmdb: credits needs a person id, got %q", id)
	}

	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}

	var body struct {
		Cast []struct {
			ID            int     `json:"id"`
			MediaType     string  `json:"media_type"`
			Title         string  `json:"title"`
			Name          string  `json:"name"`
			PosterPath    string  `json:"poster_path"`
			ReleaseDate   string  `json:"release_date"`
			FirstAir      string  `json:"first_air_date"`
			Popularity    float64 `json:"popularity"`
			VoteAverage   float64 `json:"vote_average"`
			VoteCount     int     `json:"vote_count"`
			Overview      string  `json:"overview"`
			OriginalTitle string  `json:"original_title"`
			OriginalName  string  `json:"original_name"`
		} `json:"cast"`
		Crew []struct {
			ID            int     `json:"id"`
			MediaType     string  `json:"media_type"`
			Title         string  `json:"title"`
			Name          string  `json:"name"`
			PosterPath    string  `json:"poster_path"`
			ReleaseDate   string  `json:"release_date"`
			FirstAir      string  `json:"first_air_date"`
			Popularity    float64 `json:"popularity"`
			VoteAverage   float64 `json:"vote_average"`
			VoteCount     int     `json:"vote_count"`
			Overview      string  `json:"overview"`
			OriginalTitle string  `json:"original_title"`
			OriginalName  string  `json:"original_name"`
		} `json:"crew"`
	}
	if err := c.get(ctx, "/person/"+strconv.Itoa(personID)+"/combined_credits", query, &body); err != nil {
		return nil, grpcError(err)
	}

	seen := make(map[string]bool, len(body.Cast)+len(body.Crew))
	results := make([]*pluginv1.ProviderSearchResult, 0, len(body.Cast)+len(body.Crew))
	add := func(id int, mediaType, title, original, poster, date, overview string, popularity, vote float64, votes int) {
		itemType, tmdbMedia := creditItemType(mediaType)
		if itemType == "" || title == "" {
			return
		}
		key := itemType + ":" + strconv.Itoa(id)
		if seen[key] {
			return
		}
		seen[key] = true
		results = append(results, &pluginv1.ProviderSearchResult{
			ProviderId:    strconv.Itoa(id),
			ItemType:      itemType,
			Title:         title,
			OriginalTitle: original,
			Year:          int32(yearOf(date)),
			Overview:      overview,
			ProviderIds:   providerIDStruct(map[string]string{"tmdb": strconv.Itoa(id)}),
			ImagePath:     poster,
			Rating:        vote,
			VoteCount:     int32(votes),
			Popularity:    popularity,
			TitleLanguage: "",
		})
		_ = tmdbMedia
	}

	for _, credit := range body.Cast {
		add(credit.ID, credit.MediaType, firstNonEmpty(credit.Title, credit.Name),
			firstNonEmpty(credit.OriginalTitle, credit.OriginalName), credit.PosterPath,
			firstNonEmpty(credit.ReleaseDate, credit.FirstAir), credit.Overview, credit.Popularity, credit.VoteAverage, credit.VoteCount)
	}
	for _, credit := range body.Crew {
		add(credit.ID, credit.MediaType, firstNonEmpty(credit.Title, credit.Name),
			firstNonEmpty(credit.OriginalTitle, credit.OriginalName), credit.PosterPath,
			firstNonEmpty(credit.ReleaseDate, credit.FirstAir), credit.Overview, credit.Popularity, credit.VoteAverage, credit.VoteCount)
	}

	return &pluginv1.GetListResponse{
		Results:      results,
		Page:         1,
		TotalPages:   1,
		TotalResults: int32(len(results)),
	}, nil
}

// creditItemType maps TMDB's media_type onto the contract's item type. Anything
// that is not a film or a series (a TV episode credit, a person) has no work to
// render and is dropped by the caller.
func creditItemType(mediaType string) (string, string) {
	switch mediaType {
	case "movie":
		return "movie", "movie"
	case "tv":
		return "series", "tv"
	}
	return "", ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
