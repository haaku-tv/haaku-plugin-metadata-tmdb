package provider

import (
	"context"
	"strings"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestGetMetadataMovie(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/movie/550": "movie_550.json"})
	s := f.server()

	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "550", ItemType: "movie", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	item := resp.GetItem()
	wantEqual(t, "ProviderId", item.GetProviderId(), "550")
	wantEqual(t, "ItemType", item.GetItemType(), "movie")
	wantEqual(t, "Title", item.GetTitle(), "Fight Club")
	wantEqual(t, "OriginalTitle", item.GetOriginalTitle(), "Fight Club")
	wantEqual(t, "Year", int(item.GetYear()), 1999)
	wantEqual(t, "ReleaseDate", item.GetReleaseDate(), "1999-10-15")
	wantEqual(t, "Runtime", int(item.GetRuntime()), 139)
	wantEqual(t, "Tagline", item.GetTagline(), "Mischief. Mayhem. Soap.")
	wantEqual(t, "Status", item.GetStatus(), "released")
	wantEqual(t, "ContentRating", item.GetContentRating(), "R")
	wantEqual(t, "OriginalLanguage", item.GetOriginalLanguage(), "en")
	wantEqual(t, "PosterPath", item.GetPosterPath(), "/pB8BM7pdSp6B6Ih7QZ4DrQ3PmJK.jpg")
	wantEqual(t, "BackdropPath", item.GetBackdropPath(), "/hZkgoQYus5vegHoetLkCJzb17zJ.jpg")
	wantEqual(t, "LogoPath", item.GetLogoPath(), "/logo.png")
	wantEqual(t, "TitleLanguage", item.GetTitleLanguage(), "en")
	wantEqual(t, "TitleIsFallback", item.GetTitleIsFallback(), false)
	wantSlice(t, "Genres", item.GetGenres(), []string{"Drama", "Thriller"})
	wantSlice(t, "Studios", item.GetStudios(), []string{"Regency Enterprises", "Fox 2000 Pictures"})
	wantSlice(t, "Countries", item.GetCountries(), []string{"US", "DE"})
	if len(item.GetNetworks()) != 0 {
		t.Errorf("Networks = %v, want none for a film", item.GetNetworks())
	}

	ids := item.GetProviderIds().GetFields()
	wantStringField(t, ids, "tmdb", "550")
	wantStringField(t, ids, "imdb", "tt0137523")
	if _, ok := ids["tvdb"]; ok {
		t.Error("provider_ids carries tvdb for a title whose external id is zero")
	}

	wantNumberField(t, item.GetRatings().GetFields(), "tmdb", 8.438)
	meta := item.GetMetadata().GetFields()
	wantNumberField(t, meta, "tmdb_vote_count", 29644)
	wantNumberField(t, meta, "tmdb_popularity", 61.416)
	wantStringField(t, meta, "trailer_key", "BdJKm16Co6M")

	if len(item.GetPeople()) != 5 {
		t.Fatalf("people = %d, want 5 (3 cast, 2 above-the-line crew)", len(item.GetPeople()))
	}
	lead := item.GetPeople()[0]
	wantEqual(t, "lead name", lead.GetName(), "Brad Pitt")
	wantEqual(t, "lead kind", lead.GetKind(), "cast")
	wantEqual(t, "lead character", lead.GetCharacter(), "Tyler Durden")
	wantEqual(t, "lead sort order", int(lead.GetSortOrder()), 0)
	wantEqual(t, "lead tmdb id", lead.GetTmdbId(), "287")
	wantEqual(t, "lead photo", lead.GetPhotoPath(), "/cckcYc2v0yh1tc9QjRelptcOBko.jpg")
	director := findPerson(t, item.GetPeople(), "David Fincher")
	wantEqual(t, "director kind", director.GetKind(), "crew")
	wantEqual(t, "director job", director.GetJob(), "Director")
	wantEqual(t, "director department", director.GetDepartment(), "Directing")
	for _, p := range item.GetPeople() {
		if p.GetName() == "Jeff Cronenweth" {
			t.Error("a Camera-department crew credit was mapped")
		}
	}

	if len(item.GetVideos()) != 3 {
		t.Fatalf("videos = %d, want 3", len(item.GetVideos()))
	}
	trailer := item.GetVideos()[0]
	wantEqual(t, "video kind", trailer.GetKind(), "trailer")
	wantEqual(t, "video site", trailer.GetSite(), "youtube")
	wantEqual(t, "video site key", trailer.GetSiteKey(), "BdJKm16Co6M")
	wantEqual(t, "video official", trailer.GetIsOfficial(), true)
	wantEqual(t, "video size", int(trailer.GetSizeHint()), 1080)
	wantEqual(t, "video provider key", trailer.GetProviderKey(), "5c8f5a9d0e0a26726f001234")
	wantEqual(t, "second video kind", item.GetVideos()[1].GetKind(), "teaser")
	wantEqual(t, "third video site", item.GetVideos()[2].GetSite(), "vimeo")

	req := f.lastRequest()
	wantEqual(t, "path", req.URL.Path, "/3/movie/550")
	appendFields := strings.Split(req.URL.Query().Get("append_to_response"), ",")
	for _, want := range []string{"credits", "videos", "images", "release_dates", "external_ids"} {
		if !contains(appendFields, want) {
			t.Errorf("append_to_response %v is missing %q", appendFields, want)
		}
	}
	wantEqual(t, "language", req.URL.Query().Get("language"), "en-US")
}

func TestGetMetadataMovieTitleFallback(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/movie/550": "movie_550.json"})
	s := f.server()

	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "550", ItemType: "movie", Language: "fr-FR",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	item := resp.GetItem()
	wantEqual(t, "TitleIsFallback", item.GetTitleIsFallback(), true)
	wantEqual(t, "TitleLanguage", item.GetTitleLanguage(), "en")
}

func TestGetMetadataSeries(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/tv/1396": "tv_1396.json"})
	s := f.server()

	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "1396", ItemType: "series", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	item := resp.GetItem()
	wantEqual(t, "ItemType", item.GetItemType(), "series")
	wantEqual(t, "Title", item.GetTitle(), "Breaking Bad")
	wantEqual(t, "Year", int(item.GetYear()), 2008)
	wantEqual(t, "FirstAirDate", item.GetFirstAirDate(), "2008-01-20")
	wantEqual(t, "LastAirDate", item.GetLastAirDate(), "2013-09-29")
	wantEqual(t, "SeasonCount", int(item.GetSeasonCount()), 5)
	wantEqual(t, "Status", item.GetStatus(), "ended")
	wantEqual(t, "ContentRating", item.GetContentRating(), "TV-MA")
	wantEqual(t, "BackdropPath", item.GetBackdropPath(), "/9faGSFi5jam6pDWGNd0p8JcJgXQ.jpg")
	wantSlice(t, "Genres", item.GetGenres(), []string{"Drama", "Crime"})
	wantSlice(t, "Networks", item.GetNetworks(), []string{"AMC"})
	if len(item.GetStudios()) != 0 {
		t.Errorf("Studios = %v, want none for a series", item.GetStudios())
	}
	wantNumberField(t, item.GetRatings().GetFields(), "tmdb", 8.907)

	// The creator is also credited as an executive producer in crew; a person
	// must not be listed twice.
	var gilligans int
	for _, p := range item.GetPeople() {
		if p.GetName() == "Vince Gilligan" {
			gilligans++
			wantEqual(t, "creator kind", p.GetKind(), "crew")
		}
	}
	wantEqual(t, "Vince Gilligan records", gilligans, 1)

	if len(item.GetVideos()) != 1 {
		t.Fatalf("videos = %d, want 1", len(item.GetVideos()))
	}
	wantEqual(t, "video kind", item.GetVideos()[0].GetKind(), "trailer")
	wantEqual(t, "video site key", item.GetVideos()[0].GetSiteKey(), "HhesaQXLuRY")

	req := f.lastRequest()
	appendFields := strings.Split(req.URL.Query().Get("append_to_response"), ",")
	if !contains(appendFields, "content_ratings") {
		t.Errorf("append_to_response %v is missing content_ratings", appendFields)
	}
	if contains(appendFields, "release_dates") {
		t.Errorf("a series asked for release_dates: %v", appendFields)
	}
}

func TestGetMetadataSeriesFallsBackToGenreList(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{
		"/3/tv/1397":       "tv_1397.json",
		"/3/genre/tv/list": "genre_tv_list.json",
	})
	s := f.server()

	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "1397", ItemType: "series", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	wantSlice(t, "Genres", resp.GetItem().GetGenres(), []string{"Drama"})
	wantEqual(t, "genre list path", f.lastRequest().URL.Path, "/3/genre/tv/list")
}

func TestGetMetadataByIMDbIDResolvesThroughFind(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{
		"/3/find/tt0137523": "find_imdb_tt0137523.json",
		"/3/movie/550":      "movie_550.json",
	})
	s := f.server()

	ids, err := structpb.NewStruct(map[string]any{"imdb": "tt0137523"})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}
	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ItemType: "movie", ProviderIds: ids, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	wantEqual(t, "Title", resp.GetItem().GetTitle(), "Fight Club")
	wantEqual(t, "ProviderId", resp.GetItem().GetProviderId(), "550")
	wantSlice(t, "paths", f.requestedPaths(), []string{"/3/find/tt0137523", "/3/movie/550"})
}

func TestGetMetadataMissingTitleIsNotFound(t *testing.T) {
	// No routes: the fake answers every path with TMDB's 404 body.
	f := newFakeTMDB(t, nil)
	s := f.server()

	_, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "999999", ItemType: "movie", Language: "en-US",
	})
	if got := status.Code(err); got != codes.NotFound {
		t.Fatalf("code = %v, want NotFound (%v)", got, err)
	}
}

func TestGetMetadataFallsBackToGenreList(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{
		"/3/movie/551":        "movie_551.json",
		"/3/genre/movie/list": "genre_movie_list.json",
	})
	s := f.server()

	resp, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{
		ProviderId: "551", ItemType: "movie", Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	wantSlice(t, "Genres", resp.GetItem().GetGenres(), []string{"Drama"})
	wantEqual(t, "genre list language", f.lastRequest().URL.Query().Get("language"), "en-US")
}

func TestGetPersonDetail(t *testing.T) {
	f := newFakeTMDB(t, map[string]string{"/3/person/287": "person_287.json"})
	s := f.server()

	ids, err := structpb.NewStruct(map[string]any{"tmdb": "287"})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}
	resp, err := s.GetPersonDetail(context.Background(), &pluginv1.GetPersonDetailRequest{
		ProviderIds: ids, Language: "en-US",
	})
	if err != nil {
		t.Fatalf("GetPersonDetail: %v", err)
	}
	p := resp.GetPerson()
	wantEqual(t, "Name", p.GetName(), "Brad Pitt")
	wantEqual(t, "BirthDate", p.GetBirthDate(), "1963-12-18")
	wantEqual(t, "DeathDate", p.GetDeathDate(), "")
	wantEqual(t, "Birthplace", p.GetBirthplace(), "Shawnee, Oklahoma, USA")
	wantEqual(t, "Homepage", p.GetHomepage(), "")
	wantEqual(t, "PhotoPath", p.GetPhotoPath(), "/cckcYc2v0yh1tc9QjRelptcOBko.jpg")
	wantEqual(t, "Gender", p.GetGender(), "2")
	wantEqual(t, "KnownForDepartment", p.GetKnownForDepartment(), "Acting")
	if !strings.Contains(p.GetBio(), "American actor") {
		t.Errorf("Bio = %q, want the fixture biography", p.GetBio())
	}
	wantStringField(t, p.GetProviderIds().GetFields(), "tmdb", "287")
	wantStringField(t, p.GetProviderIds().GetFields(), "imdb", "nm0000093")
}

func findPerson(t *testing.T, people []*pluginv1.PersonRecord, name string) *pluginv1.PersonRecord {
	t.Helper()
	for _, p := range people {
		if p.GetName() == name {
			return p
		}
	}
	t.Fatalf("no person named %q", name)
	return nil
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
