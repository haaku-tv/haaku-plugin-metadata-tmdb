package provider

import (
	"context"
	"net/url"
	"strconv"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// GetSeasons answers a series' season list. TMDB attaches every season summary
// to the series response, so this is one request and no per-season loop.
func (s *Server) GetSeasons(ctx context.Context, req *pluginv1.GetSeasonsRequest) (*pluginv1.GetSeasonsResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	id, ok, err := s.resolveID(ctx, c, req.GetSeriesProviderId(), pluginkitIDs(req.GetProviderIds()), true)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pluginv1.GetSeasonsResponse{}, nil
	}

	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}
	var tv TVDetail
	if err := c.get(ctx, "/tv/"+strconv.Itoa(id), query, &tv); err != nil {
		return nil, grpcError(err)
	}

	seasons := make([]*pluginv1.SeasonRecord, 0, len(tv.Seasons))
	for _, season := range tv.Seasons {
		seasons = append(seasons, &pluginv1.SeasonRecord{
			SeasonNumber:     int32(season.SeasonNumber),
			Title:            season.Name,
			Overview:         season.Overview,
			AirDate:          season.AirDate,
			PosterPath:       season.PosterPath,
			ProviderId:       seasonProviderID(season.ID),
			ProviderIds:      providerIDStruct(map[string]string{"tmdb": seasonProviderID(season.ID)}),
			TitleLanguage:    baseLanguage(req.GetLanguage()),
			OverviewLanguage: baseLanguage(req.GetLanguage()),
			EpisodeCount:     int32(season.EpisodeCount),
		})
	}
	return &pluginv1.GetSeasonsResponse{Seasons: seasons}, nil
}

// GetEpisodes answers one season's episodes, stills included.
func (s *Server) GetEpisodes(ctx context.Context, req *pluginv1.GetEpisodesRequest) (*pluginv1.GetEpisodesResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	id, ok, err := s.resolveID(ctx, c, req.GetSeriesProviderId(), pluginkitIDs(req.GetProviderIds()), true)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pluginv1.GetEpisodesResponse{}, nil
	}

	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}
	var season SeasonDetail
	path := "/tv/" + strconv.Itoa(id) + "/season/" + strconv.Itoa(int(req.GetSeasonNumber()))
	if err := c.get(ctx, path, query, &season); err != nil {
		return nil, grpcError(err)
	}

	episodes := make([]*pluginv1.EpisodeRecord, 0, len(season.Episodes))
	for _, episode := range season.Episodes {
		episodes = append(episodes, &pluginv1.EpisodeRecord{
			SeasonNumber:     int32(episode.SeasonNumber),
			EpisodeNumber:    int32(episode.EpisodeNumber),
			Title:            episode.Name,
			Overview:         episode.Overview,
			AirDate:          episode.AirDate,
			Runtime:          int32(episode.Runtime),
			StillPath:        episode.StillPath,
			ProviderIds:      providerIDStruct(map[string]string{"tmdb": strconv.Itoa(episode.ID)}),
			Ratings:          ratingsStruct(episode.VoteAverage),
			Metadata:         metadataStruct(episode.VoteCount, 0, ""),
			ProviderId:       strconv.Itoa(episode.ID),
			TitleLanguage:    baseLanguage(req.GetLanguage()),
			OverviewLanguage: baseLanguage(req.GetLanguage()),
		})
	}
	return &pluginv1.GetEpisodesResponse{Episodes: episodes}, nil
}

// seasonProviderID is a season's TMDB id as text; season zero (Specials) is a
// real season, so its id is reported like any other.
func seasonProviderID(id int) string {
	if id <= 0 {
		return ""
	}
	return strconv.Itoa(id)
}
