package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/haaku-tv/haaku-plugin-contract/pluginkit"
	"google.golang.org/protobuf/types/known/structpb"
)

// testKey is deliberately shaped like a credential so a leak is greppable in a
// failure message. It is not and never was a real TMDB key.
const testKey = "test-key-must-not-leak-1f4c"

// fakeTMDB serves committed fixtures and remembers what was asked. Tests never
// reach api.themoviedb.org: the routes are the ones a real client builds, so a
// renamed path fails here rather than in production.
type fakeTMDB struct {
	t        *testing.T
	srv      *httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	auth     []string
}

// newFakeTMDB maps a request path ("/3/search/movie") to a fixture name in
// testdata/.
func newFakeTMDB(t *testing.T, routes map[string]string) *fakeTMDB {
	t.Helper()
	f := &fakeTMDB{t: t}
	mux := http.NewServeMux()
	for path, fixture := range routes {
		fixture := fixture
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			f.record(r)
			body, err := os.ReadFile(filepath.Join("testdata", fixture))
			if err != nil {
				t.Errorf("read fixture %s: %v", fixture, err)
				http.Error(w, `{}`, http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"status_code":34,"status_message":"The resource you requested could not be found."}`)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTMDB) record(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Clone(context.Background()))
	f.auth = append(f.auth, r.Header.Get("Authorization"))
}

// server is a configured plugin server pointed at the fake.
func (f *fakeTMDB) server() *Server {
	cfg := &pluginkit.Config{}
	cfg.Set(map[string]string{"api_key": testKey})
	s := NewServer(cfg)
	s.SetBaseURL(f.srv.URL + "/3")
	return s
}

func (f *fakeTMDB) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeTMDB) lastRequest() *http.Request {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		f.t.Fatal("the plugin made no request")
	}
	return f.requests[len(f.requests)-1]
}

func (f *fakeTMDB) requestedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.requests))
	for _, r := range f.requests {
		out = append(out, r.URL.Path)
	}
	return out
}

// newEmptyConfig is a Config that has never been configured: image URL
// resolution must work without a key because it is pure string work.
func newEmptyConfig() *pluginkit.Config { return &pluginkit.Config{} }

func wantEqual[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func wantSlice(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %q, want %q", label, i, got[i], want[i])
		}
	}
}

func wantNumberField(t *testing.T, fields map[string]*structpb.Value, key string, want float64) {
	t.Helper()
	v, ok := fields[key]
	if !ok {
		t.Fatalf("struct has no field %q (has %v)", key, mapKeys(fields))
	}
	if got := v.GetNumberValue(); got != want {
		t.Errorf("%s = %v, want %v", key, got, want)
	}
}

func wantStringField(t *testing.T, fields map[string]*structpb.Value, key, want string) {
	t.Helper()
	v, ok := fields[key]
	if !ok {
		t.Fatalf("struct has no field %q (has %v)", key, mapKeys(fields))
	}
	if got := v.GetStringValue(); got != want {
		t.Errorf("%s = %q, want %q", key, got, want)
	}
}

func mapKeys(m map[string]*structpb.Value) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
