package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// TMDB's image CDN. Paths travel through the contract; only ResolveImageURL
// turns one into a URL, so a CDN change never reaches a cached row.
const imageBaseURL = "https://image.tmdb.org/t/p/"

// GetImages answers a title's or a season's gallery. The records carry TMDB
// paths and dimensions; the host resolves them at whatever size it shows.
func (s *Server) GetImages(ctx context.Context, req *pluginv1.GetImagesRequest) (*pluginv1.GetImagesResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	series := isSeries(req.GetItemType())
	person := strings.EqualFold(strings.TrimSpace(req.GetItemType()), "person")
	id, ok, err := s.resolveID(ctx, c, req.GetProviderId(), pluginkitIDs(req.GetProviderIds()), series)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pluginv1.GetImagesResponse{}, nil
	}

	language := tmdbLanguage(req.GetLanguage())
	query := url.Values{}
	if language != "" {
		query.Set("language", language)
		// Without this TMDB answers only exactly-tagged artwork, which hides a
		// film whose posters are all tagged en from a French host.
		query.Set("include_image_language", imageLanguage(req.GetLanguage()))
	}

	season := req.SeasonNumber
	var set ImageSet
	switch {
	case person:
		if err := c.get(ctx, "/person/"+strconv.Itoa(id)+"/images", query, &set); err != nil {
			return nil, grpcError(err)
		}
	case series && season != nil:
		path := fmt.Sprintf("/tv/%d/season/%d/images", id, req.GetSeasonNumber())
		if err := c.get(ctx, path, query, &set); err != nil {
			return nil, grpcError(err)
		}
	default:
		if err := c.get(ctx, "/"+mediaType(series)+"/"+strconv.Itoa(id)+"/images", query, &set); err != nil {
			return nil, grpcError(err)
		}
	}

	kinds := newImageKinds(req.GetKinds())
	var out []*pluginv1.ImageRecord
	appendImages := func(kind string, images []Image) {
		if !kinds.wants(kind) {
			return
		}
		for _, image := range images {
			if image.FilePath == "" {
				continue
			}
			record := &pluginv1.ImageRecord{
				Kind:        kind,
				Path:        image.FilePath,
				Language:    image.ISO639,
				Width:       int32(image.Width),
				Height:      int32(image.Height),
				Metadata:    imageMetadata(image),
				VoteAverage: image.VoteAverage,
				VoteCount:   int32(image.VoteCount),
			}
			if series && !person && season != nil {
				// Presence is the signal: season zero is Specials, so a
				// pointer distinguishes it from "not season-scoped".
				number := req.GetSeasonNumber()
				record.SeasonNumber = &number
			}
			out = append(out, record)
		}
	}

	switch {
	case person:
		appendImages("profile", set.Profiles)
	case series && season != nil:
		appendImages("poster", set.Posters)
		appendImages("still", set.Stills)
		appendImages("backdrop", set.Backdrops)
	default:
		appendImages("poster", set.Posters)
		appendImages("backdrop", set.Backdrops)
		appendImages("logo", set.Logos)
		appendImages("still", set.Stills)
	}
	return &pluginv1.GetImagesResponse{Images: out}, nil
}

// imageKinds is the requested kinds, or nil meaning every kind.
type imageKinds map[string]bool

func newImageKinds(kinds []string) imageKinds {
	set := make(imageKinds, len(kinds))
	for _, kind := range kinds {
		if kind = strings.ToLower(strings.TrimSpace(kind)); kind != "" {
			set[kind] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

func (k imageKinds) wants(kind string) bool {
	if k == nil {
		return true
	}
	return k[kind]
}

// imageMetadata carries the provider's aspect ratio, which a poster grid uses
// to reserve space before the image loads.
func imageMetadata(image Image) *structpb.Struct {
	if image.AspectRatio == 0 {
		return nil
	}
	return &structpb.Struct{Fields: map[string]*structpb.Value{
		"aspect_ratio": structpb.NewNumberValue(image.AspectRatio),
	}}
}

// ResolveImageURL turns one TMDB path into a CDN URL.
func (s *Server) ResolveImageURL(_ context.Context, req *pluginv1.ResolveImageURLRequest) (*pluginv1.ResolveImageURLResponse, error) {
	return &pluginv1.ResolveImageURLResponse{Url: imageURL(req.GetPath(), req.GetVariant())}, nil
}

// ResolveImageURLs is the batch form. A path that resolves to nothing maps to
// an empty string rather than being dropped, so a caller can tell "no image"
// from "not asked".
func (s *Server) ResolveImageURLs(_ context.Context, req *pluginv1.ResolveImageURLsRequest) (*pluginv1.ResolveImageURLsResponse, error) {
	urls := make(map[string]string, len(req.GetPaths()))
	for _, path := range req.GetPaths() {
		urls[path] = imageURL(path, req.GetVariant())
	}
	return &pluginv1.ResolveImageURLsResponse{Urls: urls}, nil
}

// imageURL joins a path to the CDN at a semantic size. It never errors: an
// unknown variant is a newer host's vocabulary, and failing a page over an
// unknown size hint would be worse than serving a slightly wrong one.
func imageURL(path, variant string) string {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "tmdb://")
	path = strings.TrimPrefix(path, "tmdb:")
	path = strings.TrimLeft(path, "/")
	if path == "" {
		return ""
	}
	return imageBaseURL + imageSize(variant) + "/" + path
}

// imageSize maps a semantic variant onto TMDB's width tokens. The vocabulary
// is open, so an unrecognised name is matched on its wording and then falls
// back to the smallest size: under-serving is a soft image, over-serving is a
// slow page.
func imageSize(variant string) string {
	switch strings.ToLower(strings.TrimSpace(variant)) {
	case "":
		return "w342"
	case "card":
		return "w342"
	case "featured":
		return "w780"
	case "large":
		return "w1280"
	case "full", "original":
		return "original"
	}

	variant = strings.ToLower(variant)
	switch {
	case strings.Contains(variant, "origin"), strings.Contains(variant, "full"), strings.Contains(variant, "max"):
		return "original"
	case strings.Contains(variant, "large"), strings.Contains(variant, "hero"), strings.Contains(variant, "big"):
		return "w1280"
	case strings.Contains(variant, "feature"), strings.Contains(variant, "medium"), strings.Contains(variant, "poster"):
		return "w780"
	}
	return "w342"
}
