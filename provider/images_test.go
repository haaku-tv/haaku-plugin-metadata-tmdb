package provider

import (
	"context"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

func TestGetImagesMovieHonoursKinds(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/movie/550/images": "movie_550_images.json"})
	s := f.server()

	resp, err := s.GetImages(context.Background(), &pluginv1.GetImagesRequest{
		ProviderId: "550", ItemType: "movie", Language: "en-US", Kinds: []string{"poster"},
	})
	if err != nil {
		t.Fatalf("GetImages: %v", err)
	}
	images := resp.GetImages()
	if len(images) != 2 {
		t.Fatalf("images = %d, want 2 posters", len(images))
	}
	for _, img := range images {
		wantEqual(t, "kind", img.GetKind(), "poster")
		if img.SeasonNumber != nil {
			t.Error("a film image carries a season number")
		}
	}
	first := images[0]
	wantEqual(t, "path", first.GetPath(), "/pB8BM7pdSp6B6Ih7QZ4DrQ3PmJK.jpg")
	wantEqual(t, "language", first.GetLanguage(), "en")
	wantEqual(t, "width", int(first.GetWidth()), 1000)
	wantEqual(t, "height", int(first.GetHeight()), 1500)
	wantEqual(t, "vote average", first.GetVoteAverage(), 5.5)
	wantEqual(t, "vote count", int(first.GetVoteCount()), 4)
	wantEqual(t, "request path", f.lastRequest().URL.Path, "/3/movie/550/images")
}

func TestGetImagesReturnsEveryKindWhenUnfiltered(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396/images": "tv_1396_images.json"})
	s := f.server()

	resp, err := s.GetImages(context.Background(), &pluginv1.GetImagesRequest{
		ProviderId: "1396", ItemType: "series", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetImages: %v", err)
	}
	got := map[string]int{}
	for _, img := range resp.GetImages() {
		got[img.GetKind()]++
	}
	wantEqual(t, "posters", got["poster"], 1)
	wantEqual(t, "backdrops", got["backdrop"], 1)
	wantEqual(t, "logos", got["logo"], 1)
}

func TestGetImagesSeasonScopesTheGallery(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396/season/1/images": "tv_1396_season_1_images.json"})
	s := f.server()

	season := int32(1)
	resp, err := s.GetImages(context.Background(), &pluginv1.GetImagesRequest{
		ProviderId: "1396", ItemType: "series", Language: "en-US", SeasonNumber: &season,
	})
	if err != nil {
		t.Fatalf("GetImages: %v", err)
	}
	images := resp.GetImages()
	if len(images) != 3 {
		t.Fatalf("images = %d, want 3", len(images))
	}
	kinds := map[string]int{}
	for _, img := range images {
		kinds[img.GetKind()]++
		if img.SeasonNumber == nil || img.GetSeasonNumber() != 1 {
			t.Errorf("image %s has season %v, want 1", img.GetPath(), img.SeasonNumber)
		}
	}
	wantEqual(t, "posters", kinds["poster"], 1)
	wantEqual(t, "stills", kinds["still"], 2)
}

func TestResolveImageURL(t *testing.T) {
	s := NewServer(newEmptyConfig())
	cases := []struct {
		name    string
		path    string
		variant string
		want    string
	}{
		{"card", "/pB8.jpg", "card", "https://image.tmdb.org/t/p/w342/pB8.jpg"},
		{"featured", "/pB8.jpg", "featured", "https://image.tmdb.org/t/p/w780/pB8.jpg"},
		{"large", "/pB8.jpg", "large", "https://image.tmdb.org/t/p/w1280/pB8.jpg"},
		{"full", "/pB8.jpg", "full", "https://image.tmdb.org/t/p/original/pB8.jpg"},
		{"original", "/pB8.jpg", "original", "https://image.tmdb.org/t/p/original/pB8.jpg"},
		{"empty variant", "/pB8.jpg", "", "https://image.tmdb.org/t/p/w342/pB8.jpg"},
		{"unknown variant", "/pB8.jpg", "thumbnail-ish", "https://image.tmdb.org/t/p/w342/pB8.jpg"},
		{"huge variant", "/pB8.jpg", "superlarge", "https://image.tmdb.org/t/p/w1280/pB8.jpg"},
		{"tmdb scheme", "tmdb:///pB8.jpg", "card", "https://image.tmdb.org/t/p/w342/pB8.jpg"},
		{"double slash", "//pB8.jpg", "card", "https://image.tmdb.org/t/p/w342/pB8.jpg"},
		{"empty path", "", "card", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := s.ResolveImageURL(context.Background(), &pluginv1.ResolveImageURLRequest{
				Path: tc.path, Variant: tc.variant,
			})
			if err != nil {
				t.Fatalf("ResolveImageURL: %v", err)
			}
			wantEqual(t, "url", resp.GetUrl(), tc.want)
		})
	}
}

func TestResolveImageURLs(t *testing.T) {
	s := NewServer(newEmptyConfig())
	resp, err := s.ResolveImageURLs(context.Background(), &pluginv1.ResolveImageURLsRequest{
		Paths: []string{"/a.jpg", "/b.jpg", ""}, Variant: "featured",
	})
	if err != nil {
		t.Fatalf("ResolveImageURLs: %v", err)
	}
	urls := resp.GetUrls()
	wantEqual(t, "a", urls["/a.jpg"], "https://image.tmdb.org/t/p/w780/a.jpg")
	wantEqual(t, "b", urls["/b.jpg"], "https://image.tmdb.org/t/p/w780/b.jpg")
	wantEqual(t, "empty", urls[""], "")
}
