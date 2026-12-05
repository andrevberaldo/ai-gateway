package registry

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

type fakeHealthStore struct {
	mu      sync.Mutex
	results []store.HealthResult
	cred    *store.Credential
}

func (f *fakeHealthStore) ListServices(context.Context, store.ServiceFilter) ([]store.Service, error) {
	return nil, nil
}
func (f *fakeHealthStore) GetOutboundCredential(context.Context, string) (store.Credential, error) {
	if f.cred == nil {
		return store.Credential{}, store.ErrNotFound
	}
	return *f.cred, nil
}
func (f *fakeHealthStore) SaveHealthResult(_ context.Context, r store.HealthResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = append(f.results, r)
	return nil
}

func TestHealthURLs(t *testing.T) {
	for in, want := range map[string]string{"": "", " /healthz ": "/healthz", "https://x.example/up/": "https://x.example/up"} {
		got, err := NormalizeHealthURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeHealthURL(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"healthz", "//evil.example/x", "ftp://x/y"} {
		if _, err := NormalizeHealthURL(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	got, _ := ResolveHealthURL("https://api.example/v1/mcp", "/healthz")
	if got != "https://api.example/healthz" {
		t.Errorf("resolved = %q", got)
	}
}

func TestHealthChecker(t *testing.T) {
	healthy := true
	var authz string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz = r.Header.Get("Authorization")
		if !healthy {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	sealer := auth.NewSealer([32]byte{2})
	fs := &fakeHealthStore{cred: &store.Credential{Kind: store.CredOutboundBearer, SecretEnc: sealer.Seal("s3cret")}}
	h := &HealthChecker{Store: fs, HTTP: srv.Client(), Sealer: sealer, Log: slog.New(slog.DiscardHandler), Threshold: 2}
	ctx := context.Background()
	svc := store.Service{ID: "s1", BaseURL: srv.URL + "/api", HealthURL: "/healthz", HealthStatus: store.HealthUnavailable}

	// Passing check: available right away, with the outbound credential.
	r := h.Check(ctx, svc)
	if !r.OK || r.Status != store.HealthAvailable || !r.Changed || authz != "Bearer s3cret" {
		t.Fatalf("first check: %+v (auth %q)", r, authz)
	}
	svc.HealthStatus, svc.HealthFailures = r.Status, r.Failures

	// One failure stays available (threshold 2), the second turns it unavailable.
	healthy = false
	r = h.Check(ctx, svc)
	if r.OK || r.Status != store.HealthAvailable || r.Failures != 1 || r.Changed || r.StatusCode != 500 {
		t.Fatalf("second check: %+v", r)
	}
	svc.HealthStatus, svc.HealthFailures = r.Status, r.Failures
	r = h.Check(ctx, svc)
	if r.Status != store.HealthUnavailable || !r.Changed || r.Failures != 2 {
		t.Fatalf("third check: %+v", r)
	}

	// No route: unavailable immediately, without calling anything.
	svc = store.Service{ID: "s2", BaseURL: srv.URL, HealthStatus: store.HealthAvailable}
	r = h.Check(ctx, svc)
	if r.HasRoute || r.Status != store.HealthUnavailable || r.Error != ErrNoHealthRoute {
		t.Fatalf("no route: %+v", r)
	}
}
