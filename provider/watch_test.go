package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

func TestGetWatchProvidersFiltersRegion(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/movie/550/watch/providers": "movie_550_watch_providers.json"})
	s := f.server()

	resp, err := s.GetWatchProviders(context.Background(), &pluginv1.GetWatchProvidersRequest{
		ProviderId: "550", ItemType: "movie", Region: "us",
	})
	if err != nil {
		t.Fatalf("GetWatchProviders: %v", err)
	}
	regions := resp.GetRegions()
	if len(regions) != 1 {
		t.Fatalf("regions = %d, want 1", len(regions))
	}
	us := regions[0]
	wantEqual(t, "Region", us.GetRegion(), "US")
	wantEqual(t, "Link", us.GetLink(), "https://www.themoviedb.org/movie/550-fight-club/watch?locale=US")
	if len(us.GetFlatrate()) != 2 {
		t.Fatalf("flatrate = %d, want 2", len(us.GetFlatrate()))
	}
	wantEqual(t, "flatrate name", us.GetFlatrate()[0].GetName(), "Disney Plus")
	wantEqual(t, "flatrate provider id", us.GetFlatrate()[0].GetProviderId(), "337")
	wantEqual(t, "flatrate logo", us.GetFlatrate()[0].GetLogoPath(), "/disney.jpg")
	wantEqual(t, "flatrate priority", int(us.GetFlatrate()[0].GetDisplayPriority()), 2)
	wantEqual(t, "rent count", len(us.GetRent()), 1)
	wantEqual(t, "rent name", us.GetRent()[0].GetName(), "Apple TV")
	wantEqual(t, "path", f.lastRequest().URL.Path, "/3/movie/550/watch/providers")
}

func TestGetWatchProvidersReturnsEveryRegionSorted(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396/watch/providers": "tv_1396_watch_providers.json"})
	s := f.server()

	resp, err := s.GetWatchProviders(context.Background(), &pluginv1.GetWatchProvidersRequest{
		ProviderId: "1396", ItemType: "series",
	})
	if err != nil {
		t.Fatalf("GetWatchProviders: %v", err)
	}
	regions := resp.GetRegions()
	if len(regions) != 2 {
		t.Fatalf("regions = %d, want 2", len(regions))
	}
	wantEqual(t, "first region", regions[0].GetRegion(), "GB")
	wantEqual(t, "second region", regions[1].GetRegion(), "US")
	wantEqual(t, "GB flatrate", regions[0].GetFlatrate()[0].GetName(), "Prime Video")
}
