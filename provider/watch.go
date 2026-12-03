package provider

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
)

// GetWatchProviders answers where a work can be streamed, rented or bought.
// TMDB keys the answer by region and leaves absent lists out entirely, so every
// list becomes an empty slice the host can render without a nil check.
func (s *Server) GetWatchProviders(ctx context.Context, req *pluginv1.GetWatchProvidersRequest) (*pluginv1.GetWatchProvidersResponse, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	series := isSeries(req.GetItemType())
	id, ok, err := s.resolveID(ctx, c, req.GetProviderId(), pluginkitIDs(req.GetProviderIds()), series)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pluginv1.GetWatchProvidersResponse{}, nil
	}

	query := url.Values{}
	if lang := tmdbLanguage(req.GetLanguage()); lang != "" {
		query.Set("language", lang)
	}
	var providers WatchProviders
	path := "/" + mediaType(series) + "/" + strconv.Itoa(id) + "/watch/providers"
	if err := c.get(ctx, path, query, &providers); err != nil {
		return nil, grpcError(err)
	}

	region := strings.ToUpper(strings.TrimSpace(req.GetRegion()))
	codes := make([]string, 0, len(providers.Results))
	for code := range providers.Results {
		if region != "" && code != region {
			continue
		}
		codes = append(codes, code)
	}
	// Map iteration order is random; a host diffing two answers should not see
	// regions reorder between reads.
	sort.Strings(codes)

	regions := make([]*pluginv1.WatchProviderRegion, 0, len(codes))
	for _, code := range codes {
		entry := providers.Results[code]
		regions = append(regions, &pluginv1.WatchProviderRegion{
			Region:   code,
			Link:     entry.Link,
			Flatrate: watchProviderRecords(entry.Flatrate),
			Rent:     watchProviderRecords(entry.Rent),
			Buy:      watchProviderRecords(entry.Buy),
			Free:     watchProviderRecords(entry.Free),
			Ads:      watchProviderRecords(entry.Ads),
		})
	}
	return &pluginv1.GetWatchProvidersResponse{Regions: regions}, nil
}

// watchProviderRecords maps one region's services. The provider's numeric id
// travels as text because the contract has no other shape for it.
func watchProviderRecords(list []WatchProvider) []*pluginv1.WatchProviderRecord {
	if len(list) == 0 {
		return nil
	}
	out := make([]*pluginv1.WatchProviderRecord, 0, len(list))
	for _, provider := range list {
		out = append(out, &pluginv1.WatchProviderRecord{
			ProviderId:      strconv.Itoa(provider.ProviderID),
			Name:            provider.ProviderName,
			DisplayPriority: int32(provider.DisplayPriority),
			LogoPath:        provider.LogoPath,
		})
	}
	return out
}
