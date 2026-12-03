package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

func TestGetListKinds(t *testing.T) {
	cases := []struct {
		name      string
		req       *pluginv1.GetListRequest
		fixture   string
		route     string
		wantPath  string
		wantType  string
		wantTitle string
		wantPage  int
		wantPages int
	}{
		{
			name:    "now playing",
			req:     &pluginv1.GetListRequest{Kind: "now_playing", ItemType: "movie"},
			fixture: "movie_now_playing.json", route: "/3/movie/now_playing",
			wantPath: "/3/movie/now_playing", wantType: "movie", wantTitle: "Fight Club",
			wantPage: 1, wantPages: 2,
		},
		{
			name:    "upcoming",
			req:     &pluginv1.GetListRequest{Kind: "upcoming", ItemType: "movie"},
			fixture: "movie_upcoming.json", route: "/3/movie/upcoming",
			wantPath: "/3/movie/upcoming", wantType: "movie", wantTitle: "The Matrix",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "on the air",
			req:     &pluginv1.GetListRequest{Kind: "on_the_air", ItemType: "series"},
			fixture: "tv_on_the_air.json", route: "/3/tv/on_the_air",
			wantPath: "/3/tv/on_the_air", wantType: "series", wantTitle: "Breaking Bad",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "popular film",
			req:     &pluginv1.GetListRequest{Kind: "popular", ItemType: "movie"},
			fixture: "movie_popular.json", route: "/3/movie/popular",
			wantPath: "/3/movie/popular", wantType: "movie", wantTitle: "Fight Club",
			wantPage: 1, wantPages: 5,
		},
		{
			name:    "top rated series",
			req:     &pluginv1.GetListRequest{Kind: "top_rated", ItemType: "series"},
			fixture: "tv_top_rated.json", route: "/3/tv/top_rated",
			wantPath: "/3/tv/top_rated", wantType: "series", wantTitle: "Breaking Bad",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "trending day",
			req:     &pluginv1.GetListRequest{Kind: "trending", ItemType: "movie", Sort: "day"},
			fixture: "trending_movie_day.json", route: "/3/trending/movie/day",
			wantPath: "/3/trending/movie/day", wantType: "movie", wantTitle: "Fight Club",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "trending default window",
			req:     &pluginv1.GetListRequest{Kind: "trending", ItemType: "movie"},
			fixture: "trending_movie_week.json", route: "/3/trending/movie/week",
			wantPath: "/3/trending/movie/week", wantType: "movie", wantTitle: "Fight Club",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "discover film",
			req:     &pluginv1.GetListRequest{Kind: "discover", ItemType: "movie", GenreIds: []string{"18", "53"}, Year: 1999, Sort: "popularity"},
			fixture: "discover_movie.json", route: "/3/discover/movie",
			wantPath: "/3/discover/movie", wantType: "movie", wantTitle: "Fight Club",
			wantPage: 1, wantPages: 3,
		},
		{
			name:    "discover series",
			req:     &pluginv1.GetListRequest{Kind: "discover", ItemType: "series", Year: 2008, Sort: "rating"},
			fixture: "discover_tv.json", route: "/3/discover/tv",
			wantPath: "/3/discover/tv", wantType: "series", wantTitle: "Breaking Bad",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "collection",
			req:     &pluginv1.GetListRequest{Kind: "collection", ItemType: "movie", ProviderId: "10"},
			fixture: "collection_10.json", route: "/3/collection/10",
			wantPath: "/3/collection/10", wantType: "movie", wantTitle: "Star Wars",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "similar",
			req:     &pluginv1.GetListRequest{Kind: "similar", ItemType: "movie", ProviderId: "550"},
			fixture: "movie_550_similar.json", route: "/3/movie/550/similar",
			wantPath: "/3/movie/550/similar", wantType: "movie", wantTitle: "Se7en",
			wantPage: 1, wantPages: 1,
		},
		{
			name:    "recommendations",
			req:     &pluginv1.GetListRequest{Kind: "recommendations", ItemType: "movie", ProviderId: "550"},
			fixture: "movie_550_recommendations.json", route: "/3/movie/550/recommendations",
			wantPath: "/3/movie/550/recommendations", wantType: "movie", wantTitle: "Donnie Darko",
			wantPage: 1, wantPages: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeTMDB(t, map[string]string{tc.route: tc.fixture})
			s := f.server()
			tc.req.Language = "en-US"
			resp, err := s.GetList(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("GetList: %v", err)
			}
			if len(resp.GetResults()) == 0 {
				t.Fatal("no results")
			}
			first := resp.GetResults()[0]
			wantEqual(t, "ItemType", first.GetItemType(), tc.wantType)
			wantEqual(t, "Title", first.GetTitle(), tc.wantTitle)
			wantEqual(t, "ProviderId set", first.GetProviderId() != "", true)
			wantEqual(t, "Page", int(resp.GetPage()), tc.wantPage)
			wantEqual(t, "TotalPages", int(resp.GetTotalPages()), tc.wantPages)
			wantEqual(t, "path", f.lastRequest().URL.Path, tc.wantPath)
			wantEqual(t, "language", f.lastRequest().URL.Query().Get("language"), "en-US")
		})
	}
}

func TestGetListDiscoverParameters(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/discover/movie": "discover_movie.json"})
	s := f.server()

	_, err := s.GetList(context.Background(), &pluginv1.GetListRequest{
		Kind: "discover", ItemType: "movie", GenreIds: []string{"18", "53"},
		Year: 1999, Sort: "rating", Page: 2, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetList: %v", err)
	}
	q := f.lastRequest().URL.Query()
	wantEqual(t, "with_genres", q.Get("with_genres"), "18,53")
	wantEqual(t, "primary_release_year", q.Get("primary_release_year"), "1999")
	wantEqual(t, "sort_by", q.Get("sort_by"), "vote_average.desc")
	wantEqual(t, "page", q.Get("page"), "2")
}

func TestGetListDiscoverSeriesYearParameter(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/discover/tv": "discover_tv.json"})
	s := f.server()

	_, err := s.GetList(context.Background(), &pluginv1.GetListRequest{
		Kind: "discover", ItemType: "series", Year: 2008, Sort: "title", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetList: %v", err)
	}
	q := f.lastRequest().URL.Query()
	wantEqual(t, "first_air_date_year", q.Get("first_air_date_year"), "2008")
	wantEqual(t, "sort_by", q.Get("sort_by"), "name.asc")
}

func TestGetListRejectsUnknownKind(t *testing.T) {
	f := newFakeTMDB(t, nil)
	s := f.server()

	_, err := s.GetList(context.Background(), &pluginv1.GetListRequest{Kind: "nonsense", ItemType: "movie"})
	if err == nil {
		t.Fatal("GetList accepted an unknown kind")
	}
	wantEqual(t, "requests", f.callCount(), 0)
}
