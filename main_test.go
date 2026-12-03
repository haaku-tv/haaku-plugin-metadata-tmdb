package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pluginv1 "github.com/haaku-tv/haaku-plugin-contract/plugin/v1"
	"github.com/haaku-tv/haaku-plugin-contract/pluginkit"
	"google.golang.org/protobuf/types/known/structpb"
)

// testKey is shaped like a credential so a leak is greppable. It is not a real
// TMDB key.
const testKey = "test-key-must-not-leak-1f4c"

func TestManifestIsRouteable(t *testing.T) {
	m, err := pluginkit.ParseManifest(manifestJSON)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.PluginID != "tmdb" {
		t.Errorf("plugin_id = %q, want tmdb", m.PluginID)
	}
	if m.Version != "0.1.0" {
		t.Errorf("version = %q, want 0.1.0", m.Version)
	}
	if m.Provider != "tmdb" {
		t.Errorf("provider = %q, want tmdb", m.Provider)
	}
	if m.APIVersion != "v1" {
		t.Errorf("haaku_api_version = %q, want v1", m.APIVersion)
	}
	if m.Binary != "haaku-plugin-metadata-tmdb" {
		t.Errorf("binary = %q", m.Binary)
	}
	if !m.ConfigurationCheck {
		t.Error("configuration_check is false; the host would never probe the key")
	}
	if !m.Supports(pluginkit.CapabilityMetadataProvider) || !m.Supports(pluginkit.CapabilityImageResolver) {
		t.Errorf("capabilities = %+v, want metadata_provider.v1 and image_resolver.v1", m.Capabilities)
	}
	for _, c := range m.Capabilities {
		if c.Priority != 10 {
			t.Errorf("capability %s priority = %d, want 10", c.Type, c.Priority)
		}
		if c.ID != "tmdb" {
			t.Errorf("capability %s id = %q, want tmdb", c.Type, c.ID)
		}
	}
	if got := m.RequiredConfigKeys(); len(got) != 1 || got[0] != "api_key" {
		t.Errorf("required config keys = %v, want [api_key]", got)
	}
	if len(m.GlobalConfigSchema) != 1 || m.GlobalConfigSchema[0].Type != "secret" {
		t.Errorf("config schema = %+v, want one secret field", m.GlobalConfigSchema)
	}
	if m.Presentation.DisplayName != "TMDB" {
		t.Errorf("display_name = %q", m.Presentation.DisplayName)
	}
	if m.Presentation.LicenseSPDX != "GPL-3.0-only" {
		t.Errorf("license_spdx = %q", m.Presentation.LicenseSPDX)
	}
	if m.Presentation.HomepageURL != "https://www.themoviedb.org" {
		t.Errorf("homepage_url = %q", m.Presentation.HomepageURL)
	}
}

func TestConfigureStoresTheKey(t *testing.T) {
	cfg := &pluginkit.Config{}
	lc := &lifecycle{cfg: cfg}

	resp, err := lc.Configure(context.Background(), &pluginv1.ConfigureRequest{Config: mustStruct(t, map[string]any{"api_key": testKey})})
	if err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if !resp.GetOk() {
		t.Fatalf("Configure refused a key: %s", resp.GetMessage())
	}
	if got := cfg.Get("api_key"); got != testKey {
		t.Errorf("stored key = %q, want the configured key", got)
	}

	resp, err = lc.Configure(context.Background(), &pluginv1.ConfigureRequest{Config: mustStruct(t, map[string]any{"api_key": ""})})
	if err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if resp.GetOk() {
		t.Error("Configure accepted an empty key")
	}
	if strings.Contains(resp.GetMessage(), testKey) {
		t.Errorf("Configure echoed the key: %q", resp.GetMessage())
	}
}

func TestCheckConfigurationAcceptsAWorkingKey(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("provider", "testdata", "configuration.json"))
	if err != nil {
		t.Fatalf("read configuration fixture: %v", err)
	}
	srv := configurationServer(t, http.StatusOK, string(body))
	cfg := &pluginkit.Config{}
	cfg.Set(map[string]string{"api_key": testKey})
	lc := &lifecycle{cfg: cfg, baseURL: srv.URL + "/3"}

	resp, err := lc.CheckConfiguration(context.Background(), &pluginv1.CheckConfigurationRequest{})
	if err != nil {
		t.Fatalf("CheckConfiguration: %v", err)
	}
	if !resp.GetOk() {
		t.Fatalf("CheckConfiguration rejected a working key: %s", resp.GetMessage())
	}
}

func TestCheckConfigurationReportsStatusWithoutTheKey(t *testing.T) {
	body := `{"status_code":7,"status_message":"Invalid API key: ` + testKey + `"}`
	srv := configurationServer(t, http.StatusUnauthorized, body)
	cfg := &pluginkit.Config{}
	cfg.Set(map[string]string{"api_key": testKey})
	lc := &lifecycle{cfg: cfg, baseURL: srv.URL + "/3"}

	resp, err := lc.CheckConfiguration(context.Background(), &pluginv1.CheckConfigurationRequest{})
	if err != nil {
		t.Fatalf("CheckConfiguration: %v", err)
	}
	if resp.GetOk() {
		t.Error("CheckConfiguration accepted a rejected key")
	}
	if !strings.Contains(resp.GetMessage(), "401") {
		t.Errorf("message %q does not name the status code", resp.GetMessage())
	}
	if strings.Contains(resp.GetMessage(), testKey) {
		t.Errorf("message leaks the key: %q", resp.GetMessage())
	}
}

func TestCheckConfigurationBeforeConfigure(t *testing.T) {
	lc := &lifecycle{cfg: &pluginkit.Config{}}
	resp, err := lc.CheckConfiguration(context.Background(), &pluginv1.CheckConfigurationRequest{})
	if err != nil {
		t.Fatalf("CheckConfiguration: %v", err)
	}
	if resp.GetOk() {
		t.Error("CheckConfiguration passed before Configure")
	}
	if !strings.Contains(resp.GetMessage(), pluginkit.ErrNotConfigured.Error()) {
		t.Errorf("message %q does not say the plugin is not configured", resp.GetMessage())
	}
}

// buildPluginBinary builds the real plugin once per test that needs it.
func buildPluginBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "haaku-plugin-metadata-tmdb")
	build := exec.Command("go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return binary
}

// TestBinaryPrintsItsManifest builds the real binary and runs it: the manifest
// the host reads must be the one compiled into the process, not a file the
// working directory happened to hold.
func TestBinaryPrintsItsManifest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the plugin binary")
	}
	binary := buildPluginBinary(t)
	output, err := exec.Command(binary, "manifest").Output()
	if err != nil {
		t.Fatalf("plugin manifest: %v", err)
	}
	m, err := pluginkit.ParseManifest(output)
	if err != nil {
		t.Fatalf("the binary printed a manifest the host cannot parse: %v", err)
	}
	if m.PluginID != "tmdb" || m.Version != "0.1.0" {
		t.Errorf("manifest = %q %q, want tmdb 0.1.0", m.PluginID, m.Version)
	}
}

// TestBinaryServesTheContract starts the real process with the handshake
// cookie and reads its handshake line. A binary that prints a manifest but
// never starts a gRPC server would pass every manifest test and fail every
// host read, so this is the one check the host cannot do for it.
func TestBinaryServesTheContract(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the plugin binary")
	}
	binary := buildPluginBinary(t)
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(),
		pluginkit.MagicCookieKey+"="+pluginkit.MagicCookieValue,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start plugin: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	lines := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			lines <- scanner.Text()
		}
	}()

	select {
	case line := <-lines:
		if !strings.Contains(line, "grpc") {
			t.Errorf("handshake %q does not name the gRPC protocol", line)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the plugin printed no handshake line")
	}
}

// configurationServer answers /3/configuration with the given status and body,
// counting requests so "one configuration call" is testable.
func configurationServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/3/configuration" {
			t.Errorf("unexpected probe path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func mustStruct(t *testing.T, values map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(values)
	if err != nil {
		t.Fatalf("structpb.NewStruct: %v", err)
	}
	return s
}
