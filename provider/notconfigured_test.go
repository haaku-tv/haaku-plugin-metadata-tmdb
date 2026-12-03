package provider

import (
	"context"
	"strings"
	"testing"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"github.com/haaku-tv/haaku-plugin-contract/pluginkit"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEveryCallFailsBeforeConfigure(t *testing.T) {
	f := newFakeTMDB(t, nil)
	s := NewServer(&pluginkit.Config{})
	s.SetBaseURL(f.srv.URL + "/3")

	ctx := context.Background()
	calls := []struct {
		name string
		call func() error
	}{
		{"Search", func() error {
			_, err := s.Search(ctx, &pluginv1.SearchMetadataRequest{Query: "fight"})
			return err
		}},
		{"GetMetadata", func() error {
			_, err := s.GetMetadata(ctx, &pluginv1.GetMetadataRequest{ProviderId: "550", ItemType: "movie"})
			return err
		}},
		{"GetPersonDetail", func() error {
			_, err := s.GetPersonDetail(ctx, &pluginv1.GetPersonDetailRequest{})
			return err
		}},
		{"GetSeasons", func() error {
			_, err := s.GetSeasons(ctx, &pluginv1.GetSeasonsRequest{SeriesProviderId: "1396"})
			return err
		}},
		{"GetEpisodes", func() error {
			_, err := s.GetEpisodes(ctx, &pluginv1.GetEpisodesRequest{SeriesProviderId: "1396", SeasonNumber: 1})
			return err
		}},
		{"GetImages", func() error {
			_, err := s.GetImages(ctx, &pluginv1.GetImagesRequest{ProviderId: "550", ItemType: "movie"})
			return err
		}},
		{"GetList", func() error {
			_, err := s.GetList(ctx, &pluginv1.GetListRequest{Kind: "popular", ItemType: "movie"})
			return err
		}},
		{"GetWatchProviders", func() error {
			_, err := s.GetWatchProviders(ctx, &pluginv1.GetWatchProvidersRequest{ProviderId: "550", ItemType: "movie"})
			return err
		}},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("call succeeded before Configure")
			}
			if got := status.Code(err); got != codes.FailedPrecondition {
				t.Fatalf("code = %v, want FailedPrecondition (%v)", got, err)
			}
			if !strings.Contains(status.Convert(err).Message(), pluginkit.ErrNotConfigured.Error()) {
				t.Errorf("message %q does not carry pluginkit.ErrNotConfigured", status.Convert(err).Message())
			}
		})
	}
	if n := f.callCount(); n != 0 {
		t.Errorf("made %d provider requests before Configure, want 0", n)
	}
}

func TestEmptyAPIKeyIsNotConfigured(t *testing.T) {
	cfg := &pluginkit.Config{}
	cfg.Set(map[string]string{"api_key": ""})
	s := NewServer(cfg)

	_, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{Query: "fight"})
	if got := status.Code(err); got != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition", got)
	}
}
