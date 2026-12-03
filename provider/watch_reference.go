package provider

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// watchProviderReference answers the "watch_providers" reference kind: the
// catalogue of streaming/rental services TMDB knows about, per item type.
//
// It exists because a watch-now page needs the SERVICE list before it needs any
// one title's availability: "what can I watch on" is a catalogue question, and a
// plugin that answered only per-title regions left that page with zero sources.
// THE SHAPE IS PER REGION, not per service: the host's catalogue route lists
// what one country can watch, so an entry is (region, provider). TMDB answers
// one call with every region a provider serves — `display_priorities` is a map
// of country to rank — so the expansion happens here and costs one request, not
// one per country.
func (s *Server) watchProviderReference(ctx context.Context, c *Client, req *pluginv1.GetReferenceRequest) (*pluginv1.GetReferenceResponse, error) {
	mediaType := "movie"
	if isSeries(req.GetItemType()) {
		mediaType = "tv"
	}
	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}

	var body struct {
		Results []struct {
			ProviderID        int            `json:"provider_id"`
			ProviderName      string         `json:"provider_name"`
			DisplayPriority   int            `json:"display_priority"`
			DisplayPriorities map[string]int `json:"display_priorities"`
			LogoPath          string         `json:"logo_path"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/watch/providers/"+mediaType, query, &body); err != nil {
		return nil, grpcError(err)
	}

	// A provider that carries no per-region priorities is still a service, but it
	// answers no country's page; the host drops an entry without a two-letter
	// country, so it is skipped here rather than sent to be discarded.
	out := &pluginv1.GetReferenceResponse{Entries: make([]*pluginv1.ReferenceEntry, 0, len(body.Results)*4)}
	for _, row := range body.Results {
		if row.ProviderName == "" || len(row.DisplayPriorities) == 0 {
			continue
		}
		id := strconv.Itoa(row.ProviderID)
		regions := make([]string, 0, len(row.DisplayPriorities))
		for region := range row.DisplayPriorities {
			regions = append(regions, region)
		}
		sort.Strings(regions)
		for _, region := range regions {
			out.Entries = append(out.Entries, &pluginv1.ReferenceEntry{
				Id:   id,
				Name: row.ProviderName,
				Kind: "watch_providers",
				// Code is the region this service serves. The logo PATH travels
				// nowhere here: a catalogue row is a name and an id, and a page
				// that wants the logo resolves it per title.
				Code: strings.ToUpper(strings.TrimSpace(region)),
			})
		}
	}
	return out, nil
}
