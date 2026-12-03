// Command haaku-plugin-metadata-tmdb is haaku's TMDB metadata plugin.
//
// It is a separate process, not a library: the haaku server spawns it, hands
// it the owner's TMDB key through Configure, and asks it about titles over
// gRPC. That is why nothing here reads the environment for a credential — a
// key belongs to a deployment, is typed into the host's plugin settings, and
// lives in memory for as long as this process does.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"github.com/haaku-tv/haaku-plugin-contract/pluginkit"

	"github.com/haaku-tv/haaku-plugin-metadata-tmdb/provider"
)

//go:embed manifest.json
var manifestJSON []byte

func main() {
	manifest, err := pluginkit.ParseManifest(manifestJSON)
	if err != nil {
		// A manifest the host cannot route is fatal: serving anyway would make
		// the plugin look installed while answering nothing.
		fmt.Fprintln(os.Stderr, "haaku-plugin-metadata-tmdb:", err)
		os.Exit(1)
	}

	cfg := &pluginkit.Config{}
	pluginkit.Serve(pluginkit.Options{
		ManifestJSON: manifestJSON,
		// One server serves both capabilities; pluginkit notices that Metadata
		// also implements ImageResolver and advertises image_resolver.v1.
		Metadata:  provider.NewServer(cfg),
		Lifecycle: &lifecycle{cfg: cfg, manifest: manifest},
	})
}

// lifecycle is the Plugin service: it owns the credential and the answer to
// "can this credential reach TMDB".
type lifecycle struct {
	pluginv1.UnimplementedPluginServer

	cfg      *pluginkit.Config
	manifest *pluginkit.Manifest
	// baseURL is empty in production (DefaultBaseURL) and a test server in
	// tests; the key is never in it.
	baseURL string
}

// Configure stores the key the host collected. It refuses an empty key rather
// than reporting success and failing every later read: the host turns a
// refused Configure into a configuration error with a name.
func (l *lifecycle) Configure(_ context.Context, req *pluginv1.ConfigureRequest) (*pluginv1.ConfigureResponse, error) {
	values := pluginkit.ConfigMap(req.GetConfig())
	key := strings.TrimSpace(values["api_key"])
	if key == "" {
		return &pluginv1.ConfigureResponse{
			Ok:      false,
			Message: "api_key is required: create a TMDB API key in your account settings and enter it here",
		}, nil
	}
	l.cfg.Set(map[string]string{"api_key": key})
	return &pluginv1.ConfigureResponse{Ok: true}, nil
}

// CheckConfiguration spends one GET /configuration to prove the key. It
// reports the status code, never the key: the host shows this message to an
// owner, and an owner's screen is not a place for a credential.
func (l *lifecycle) CheckConfiguration(ctx context.Context, _ *pluginv1.CheckConfigurationRequest) (*pluginv1.CheckConfigurationResponse, error) {
	if !l.cfg.Configured() || l.cfg.Get("api_key") == "" {
		return &pluginv1.CheckConfigurationResponse{Ok: false, Message: pluginkit.ErrNotConfigured.Error()}, nil
	}

	client := provider.NewClient(l.baseURL, l.cfg.Get("api_key"))
	statusCode, err := client.Check(ctx)
	if err != nil {
		var apiErr *provider.APIError
		if errors.As(err, &apiErr) {
			return &pluginv1.CheckConfigurationResponse{
				Ok:      false,
				Message: fmt.Sprintf("TMDB rejected the configured API key: HTTP %d", apiErr.Status),
			}, nil
		}
		return &pluginv1.CheckConfigurationResponse{
			Ok:      false,
			Message: "could not reach TMDB: " + err.Error(),
		}, nil
	}
	return &pluginv1.CheckConfigurationResponse{
		Ok:      true,
		Message: fmt.Sprintf("TMDB answered HTTP %d", statusCode),
	}, nil
}

// GetInfo is what the plugin is, from the manifest it ships.
func (l *lifecycle) GetInfo(context.Context, *pluginv1.GetInfoRequest) (*pluginv1.GetInfoResponse, error) {
	return &pluginv1.GetInfoResponse{
		Id:       l.manifest.PluginID,
		Name:     l.manifest.Presentation.DisplayName,
		Version:  l.manifest.Version,
		Provider: l.manifest.Provider,
	}, nil
}
