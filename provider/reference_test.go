package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// TestGetReferenceGenres pins that the genre list is per item type: a filter UI
// offering film genres to a series discover call hands TMDB an id it does not
// know, and the rail comes back empty.
func TestGetReferenceGenres(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{
		"/3/genre/movie/list": "reference_genres_movie.json",
		"/3/genre/tv/list":    "reference_genres_tv.json",
	})
	s := f.server()

	movie, err := s.GetReference(context.Background(), &pluginv1.GetReferenceRequest{
		Kind: "genres", ItemType: "movie", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetReference(genres, movie): %v", err)
	}
	if len(movie.GetEntries()) != 2 {
		t.Fatalf("movie genres = %d, want 2", len(movie.GetEntries()))
	}
	wantEqual(t, "first genre id", movie.GetEntries()[0].GetId(), "18")
	wantEqual(t, "first genre name", movie.GetEntries()[0].GetName(), "Drama")
	wantEqual(t, "genre kind", movie.GetEntries()[0].GetKind(), "genres")
	wantEqual(t, "language query", f.lastRequest().URL.Query().Get("language"), "en-US")

	series, err := s.GetReference(context.Background(), &pluginv1.GetReferenceRequest{
		Kind: "genres", ItemType: "series",
	})
	if err != nil {
		t.Fatalf("GetReference(genres, series): %v", err)
	}
	if len(series.GetEntries()) != 2 || series.GetEntries()[1].GetId() != "10765" {
		t.Fatalf("series genres = %+v, want the TV list", series.GetEntries())
	}
}

// TestGetReferenceCountriesAndLanguages covers the other two vocabularies a
// filter UI needs, including the native language name a picker should show.
func TestGetReferenceCountriesAndLanguages(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{
		"/3/configuration/countries": "reference_countries.json",
		"/3/configuration/languages": "reference_languages.json",
	})
	s := f.server()

	countries, err := s.GetReference(context.Background(), &pluginv1.GetReferenceRequest{Kind: "countries"})
	if err != nil {
		t.Fatalf("GetReference(countries): %v", err)
	}
	if len(countries.GetEntries()) != 2 {
		t.Fatalf("countries = %d, want 2", len(countries.GetEntries()))
	}
	wantEqual(t, "country code", countries.GetEntries()[0].GetCode(), "US")
	wantEqual(t, "country name", countries.GetEntries()[0].GetName(), "United States of America")

	languages, err := s.GetReference(context.Background(), &pluginv1.GetReferenceRequest{Kind: "languages"})
	if err != nil {
		t.Fatalf("GetReference(languages): %v", err)
	}
	wantEqual(t, "language code", languages.GetEntries()[1].GetCode(), "ja")
	wantEqual(t, "language native name", languages.GetEntries()[1].GetName(), "日本語")
}

// TestGetReferenceUnknownKindIsEmpty is the forward-compatibility rule: a host
// that knows a vocabulary this plugin does not must get "none", not an error.
func TestGetReferenceUnknownKindIsEmpty(t *testing.T) {
	f := newFakeTMDB(t, nil)
	s := f.server()

	resp, err := s.GetReference(context.Background(), &pluginv1.GetReferenceRequest{Kind: "moods"})
	if err != nil {
		t.Fatalf("GetReference(moods): %v", err)
	}
	if len(resp.GetEntries()) != 0 {
		t.Fatalf("entries = %v, want none", resp.GetEntries())
	}
	if f.callCount() != 0 {
		t.Fatalf("an unknown kind made %d requests, want 0", f.callCount())
	}
}
