package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

func TestGetSeasons(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396": "tv_1396.json"})
	s := f.server()

	resp, err := s.GetSeasons(context.Background(), &pluginv1.GetSeasonsRequest{
		SeriesProviderId: "1396", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetSeasons: %v", err)
	}
	seasons := resp.GetSeasons()
	if len(seasons) != 2 {
		t.Fatalf("seasons = %d, want 2", len(seasons))
	}
	specials := seasons[0]
	wantEqual(t, "specials number", int(specials.GetSeasonNumber()), 0)
	wantEqual(t, "specials title", specials.GetTitle(), "Specials")
	wantEqual(t, "specials episodes", int(specials.GetEpisodeCount()), 9)

	first := seasons[1]
	wantEqual(t, "season number", int(first.GetSeasonNumber()), 1)
	wantEqual(t, "season title", first.GetTitle(), "Season 1")
	wantEqual(t, "season air date", first.GetAirDate(), "2008-01-20")
	wantEqual(t, "season poster", first.GetPosterPath(), "/season1.jpg")
	wantEqual(t, "season episodes", int(first.GetEpisodeCount()), 7)
	wantEqual(t, "season provider id", first.GetProviderId(), "3572")
	if first.GetOverview() == "" {
		t.Error("season overview is empty")
	}
}

func TestGetEpisodes(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396/season/1": "tv_1396_season_1.json"})
	s := f.server()

	resp, err := s.GetEpisodes(context.Background(), &pluginv1.GetEpisodesRequest{
		SeriesProviderId: "1396", SeasonNumber: 1, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetEpisodes: %v", err)
	}
	episodes := resp.GetEpisodes()
	if len(episodes) != 2 {
		t.Fatalf("episodes = %d, want 2", len(episodes))
	}
	pilot := episodes[0]
	wantEqual(t, "season", int(pilot.GetSeasonNumber()), 1)
	wantEqual(t, "episode", int(pilot.GetEpisodeNumber()), 1)
	wantEqual(t, "title", pilot.GetTitle(), "Pilot")
	wantEqual(t, "air date", pilot.GetAirDate(), "2008-01-20")
	wantEqual(t, "runtime", int(pilot.GetRuntime()), 58)
	wantEqual(t, "still", pilot.GetStillPath(), "/still1.jpg")
	wantEqual(t, "provider id", pilot.GetProviderId(), "62085")
	wantNumberField(t, pilot.GetRatings().GetFields(), "tmdb", 8.4)
	wantEqual(t, "second episode title", episodes[1].GetTitle(), "Cat's in the Bag...")
	wantEqual(t, "request path", f.lastRequest().URL.Path, "/3/tv/1396/season/1")
}
