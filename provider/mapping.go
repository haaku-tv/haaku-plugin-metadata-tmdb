package provider

// This file is the small mappings between TMDB's vocabulary and the
// contract's: how a score, a provider id, a status word and a certification
// become the shapes a host understands. They are separate from the title
// builders because they are reused by search, seasons and rails alike.

import (
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// trailerKey is the video a host embeds on the title page. It is always a
// YouTube record: any other site needs its own player.
func trailerKey(videos []*pluginv1.VideoRecord) string {
	for _, video := range videos {
		if video.GetSite() == "youtube" && video.GetKind() == "trailer" && video.GetIsOfficial() {
			return video.GetSiteKey()
		}
	}
	for _, video := range videos {
		if video.GetSite() == "youtube" && video.GetKind() == "trailer" {
			return video.GetSiteKey()
		}
	}
	for _, video := range videos {
		if video.GetSite() == "youtube" && video.GetKind() == "teaser" {
			return video.GetSiteKey()
		}
	}
	return ""
}

// videoKind normalises TMDB's title-cased type into the contract's open
// lowercase vocabulary.
func videoKind(tmdbType string) string {
	switch strings.ToLower(strings.TrimSpace(tmdbType)) {
	case "trailer":
		return "trailer"
	case "teaser":
		return "teaser"
	case "featurette":
		return "featurette"
	case "clip":
		return "clip"
	case "behind the scenes":
		return "behind_the_scenes"
	case "bloopers":
		return "bloopers"
	case "opening credits":
		return "opening_credits"
	default:
		return "other"
	}
}

// ratingsStruct carries the audience score under the provider's own key. The
// contract calls ratings a map so a chain can hold two providers' scores; this
// plugin only ever writes "tmdb".
func ratingsStruct(average float64) *structpb.Struct {
	fields := make(map[string]*structpb.Value, 1)
	if average > 0 {
		fields["tmdb"] = structpb.NewNumberValue(average)
	}
	return &structpb.Struct{Fields: fields}
}

// metadataStruct carries the extra provider facts a title page shows but the
// contract has no field for. Numbers stay numbers so a host can format them.
func metadataStruct(voteCount int, popularity float64, trailer string) *structpb.Struct {
	fields := map[string]*structpb.Value{
		"tmdb_vote_count": structpb.NewNumberValue(float64(voteCount)),
	}
	if popularity > 0 {
		fields["tmdb_popularity"] = structpb.NewNumberValue(popularity)
	}
	if trailer != "" {
		fields["trailer_key"] = structpb.NewStringValue(trailer)
	}
	return &structpb.Struct{Fields: fields}
}

// providerIDStruct renders provider ids and drops empty ones: an empty string
// in provider_ids reads as "known to have none" rather than "unknown".
func providerIDStruct(ids map[string]string) *structpb.Struct {
	fields := make(map[string]*structpb.Value, len(ids))
	for key, value := range ids {
		if value == "" {
			continue
		}
		fields[key] = structpb.NewStringValue(value)
	}
	return &structpb.Struct{Fields: fields}
}

func externalIDs(tmdbID int, external *ExternalIDs) map[string]string {
	ids := map[string]string{"tmdb": strconv.Itoa(tmdbID)}
	if external == nil {
		return ids
	}
	if external.IMDbID != "" {
		ids["imdb"] = external.IMDbID
	}
	if external.TVDBID > 0 {
		ids["tvdb"] = strconv.Itoa(external.TVDBID)
	}
	return ids
}

// titleAliases reports the original title when the requested language's title
// differs from it, which is what a search list needs to disambiguate a remake.
func titleAliases(title, originalTitle, originalLanguage string) []*pluginv1.TitleAlias {
	originalTitle = strings.TrimSpace(originalTitle)
	if originalTitle == "" || strings.EqualFold(strings.TrimSpace(title), originalTitle) {
		return nil
	}
	return []*pluginv1.TitleAlias{{
		Title:    originalTitle,
		Language: baseLanguage(originalLanguage),
		Kind:     "original",
	}}
}

// normalizeStatus maps TMDB's words onto the contract's normalised set. An
// unmapped status is empty rather than a guess: "Canceled" is not "ended", and
// a host that sees "" shows nothing instead of something wrong.
func normalizeStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "returning series":
		return "returning"
	case "ended":
		return "ended"
	case "released":
		return "released"
	case "in production", "post production", "planned":
		return "in_production"
	}
	return ""
}

// movieContentRating prefers the theatrical certification (release type 3) for
// the requested language's country, falling back to any certification that
// country has for the film.
func movieContentRating(releaseDates *ReleaseDates, requested string) string {
	country := languageCountry(requested)
	if country == "" || releaseDates == nil {
		return ""
	}
	for _, entry := range releaseDates.Results {
		if !strings.EqualFold(entry.ISO3166, country) {
			continue
		}
		for _, date := range entry.ReleaseDates {
			if date.Type == 3 && date.Certification != "" {
				return date.Certification
			}
		}
		for _, date := range entry.ReleaseDates {
			if date.Certification != "" {
				return date.Certification
			}
		}
	}
	return ""
}

// tvContentRating is the series equivalent: TMDB keeps one rating per country
// on content_ratings rather than per release.
func tvContentRating(contentRatings *ContentRatings, requested string) string {
	country := languageCountry(requested)
	if country == "" || contentRatings == nil {
		return ""
	}
	for _, rating := range contentRatings.Results {
		if strings.EqualFold(rating.ISO3166, country) {
			return rating.Rating
		}
	}
	return ""
}

// preferredLogo picks the logo in the requested language, then English, then
// whatever the provider has: a language-neutral logo is better than none.
func preferredLogo(images *ImageSet, requested string) string {
	if images == nil || len(images.Logos) == 0 {
		return ""
	}
	wanted := baseLanguage(requested)
	for _, logo := range images.Logos {
		if wanted != "" && strings.EqualFold(logo.ISO639, wanted) {
			return logo.FilePath
		}
	}
	for _, logo := range images.Logos {
		if strings.EqualFold(logo.ISO639, "en") {
			return logo.FilePath
		}
	}
	for _, logo := range images.Logos {
		if logo.ISO639 == "" {
			return logo.FilePath
		}
	}
	return images.Logos[0].FilePath
}

func companyNames(companies []Company) []string {
	if len(companies) == 0 {
		return nil
	}
	names := make([]string, 0, len(companies))
	seen := make(map[string]bool, len(companies))
	for _, company := range companies {
		name := strings.TrimSpace(company.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

func networkNames(networks []Network) []string {
	if len(networks) == 0 {
		return nil
	}
	names := make([]string, 0, len(networks))
	seen := make(map[string]bool, len(networks))
	for _, network := range networks {
		name := strings.TrimSpace(network.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// countryCodes uses production countries and falls back to TMDB's origin
// country list, which is the only one some titles carry.
func countryCodes(countries []Country, origin []string) []string {
	if len(countries) > 0 {
		codes := make([]string, 0, len(countries))
		for _, country := range countries {
			if code := strings.TrimSpace(country.ISO3166); code != "" {
				codes = append(codes, strings.ToUpper(code))
			}
		}
		if len(codes) > 0 {
			return codes
		}
	}
	if len(origin) == 0 {
		return nil
	}
	codes := make([]string, 0, len(origin))
	for _, code := range origin {
		if code = strings.TrimSpace(code); code != "" {
			codes = append(codes, strings.ToUpper(code))
		}
	}
	return codes
}

// pluginkitIDs flattens provider_ids; a nil Struct is an empty map.
func pluginkitIDs(s *structpb.Struct) map[string]string {
	if s == nil {
		return nil
	}
	out := make(map[string]string, len(s.GetFields()))
	for key, value := range s.GetFields() {
		out[key] = value.GetStringValue()
	}
	return out
}
