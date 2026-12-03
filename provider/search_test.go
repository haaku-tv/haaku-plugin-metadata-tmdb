package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestSearchMovieMapsResult(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/search/movie": "search_movie.json"})
	s := f.server()

	resp, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{
		Query: "Fight Club", ItemType: "movie", Year: 1999, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("got %d results, want 1", len(resp.GetResults()))
	}
	r := resp.GetResults()[0]
	wantEqual(t, "ProviderId", r.GetProviderId(), "550")
	wantEqual(t, "ItemType", r.GetItemType(), "movie")
	wantEqual(t, "Title", r.GetTitle(), "Fight Club")
	wantEqual(t, "OriginalTitle", r.GetOriginalTitle(), "Fight Club")
	wantEqual(t, "Year", int(r.GetYear()), 1999)
	wantEqual(t, "OriginalLanguage", r.GetOriginalLanguage(), "en")
	wantEqual(t, "ImagePath", r.GetImagePath(), "/pB8BM7pdSp6B6Ih7QZ4DrQ3PmJK.jpg")
	wantEqual(t, "Rating", r.GetRating(), 8.438)
	wantEqual(t, "VoteCount", int(r.GetVoteCount()), 29644)
	wantEqual(t, "Popularity", r.GetPopularity(), 61.416)
	wantEqual(t, "TitleLanguage", r.GetTitleLanguage(), "en")
	wantEqual(t, "TitleIsFallback", r.GetTitleIsFallback(), false)
	if r.GetOverview() == "" {
		t.Error("Overview is empty")
	}
	if got := r.GetProviderIds().GetFields()["tmdb"].GetStringValue(); got != "550" {
		t.Errorf("provider_ids.tmdb = %q, want 550", got)
	}

	req := f.lastRequest()
	wantEqual(t, "path", req.URL.Path, "/3/search/movie")
	q := req.URL.Query()
	wantEqual(t, "query", q.Get("query"), "Fight Club")
	wantEqual(t, "year", q.Get("year"), "1999")
	wantEqual(t, "language", q.Get("language"), "en-US")
	wantEqual(t, "Authorization", f.auth[0], "Bearer "+testKey)
	if _, ok := q["api_key"]; ok {
		t.Error("api_key was put in the query; the key belongs in the Authorization header")
	}
}

func TestSearchSeriesUsesTVEndpoint(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/search/tv": "search_tv.json"})
	s := f.server()

	resp, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{
		Query: "Breaking Bad", ItemType: "series", Year: 2008, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("got %d results, want 1", len(resp.GetResults()))
	}
	r := resp.GetResults()[0]
	wantEqual(t, "ItemType", r.GetItemType(), "series")
	wantEqual(t, "Title", r.GetTitle(), "Breaking Bad")
	wantEqual(t, "Year", int(r.GetYear()), 2008)
	wantEqual(t, "ProviderId", r.GetProviderId(), "1396")

	req := f.lastRequest()
	wantEqual(t, "path", req.URL.Path, "/3/search/tv")
	wantEqual(t, "first_air_date_year", req.URL.Query().Get("first_air_date_year"), "2008")
}

func TestSearchAllUsesMultiAndDropsPeople(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/search/multi": "search_multi.json"})
	s := f.server()

	resp, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{Query: "fight", Language: "en-US"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(resp.GetResults()) != 2 {
		t.Fatalf("got %d results, want 2 (the person result must be dropped)", len(resp.GetResults()))
	}
	wantEqual(t, "first ItemType", resp.GetResults()[0].GetItemType(), "movie")
	wantEqual(t, "second ItemType", resp.GetResults()[1].GetItemType(), "series")
	wantEqual(t, "path", f.lastRequest().URL.Path, "/3/search/multi")
}

func TestSearchByIMDbIDUsesFind(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/find/tt0137523": "find_imdb_tt0137523.json"})
	s := f.server()

	ids, err := structpb.NewStruct(map[string]any{"imdb": "tt0137523"})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}
	resp, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{
		ItemType: "movie", ProviderIds: ids, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("got %d results, want 1", len(resp.GetResults()))
	}
	wantEqual(t, "ProviderId", resp.GetResults()[0].GetProviderId(), "550")
	wantEqual(t, "Title", resp.GetResults()[0].GetTitle(), "Fight Club")

	req := f.lastRequest()
	wantEqual(t, "path", req.URL.Path, "/3/find/tt0137523")
	wantEqual(t, "external_source", req.URL.Query().Get("external_source"), "imdb_id")
}
