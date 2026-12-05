package registry

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// ErrNoHealthRoute is the health error of a service without a health route.
const ErrNoHealthRoute = "no health route configured"

// NormalizeHealthURL accepts an absolute http(s) URL or a path that starts
// with "/" (resolved against the service's host). Empty stays empty.
func NormalizeHealthURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		if _, err := url.Parse(raw); err != nil {
			return "", httpx.BadRequest("invalid health_url path")
		}
		return raw, nil
	}
	u, err := normalizeURL(raw)
	if err != nil {
		return "", httpx.BadRequest("health_url must be an absolute http(s) URL or a path such as /healthz")
	}
	return u, nil
}

// ResolveHealthURL turns the stored health route into the URL to call.
func ResolveHealthURL(baseURL, health string) (string, error) {
	if health == "" {
		return "", fmt.Errorf("%s", ErrNoHealthRoute)
	}
	if !strings.HasPrefix(health, "/") {
		return health, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(health)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(ref).String(), nil
}

// HealthStore is the subset of the database the checker uses.
type HealthStore interface {
	ListServices(ctx context.Context, f store.ServiceFilter) ([]store.Service, error)
	GetOutboundCredential(ctx context.Context, serviceID string) (store.Credential, error)
	SaveHealthResult(ctx context.Context, r store.HealthResult) error
}

// HealthChecker calls each service's health route periodically. A service
// becomes available after one 2xx answer and unavailable after Threshold
// failures in a row (or right away when it has no health route).
type HealthChecker struct {
	Store     HealthStore
	HTTP      *http.Client
	Sealer    *auth.Sealer
	Metrics   *obs.Metrics
	Log       *slog.Logger
	Interval  time.Duration
	Threshold int // consecutive failures before going unavailable; default 2
	Workers   int // parallel checks; default 8
}

// Run checks every service right away and then on each interval.
func (h *HealthChecker) Run(ctx context.Context) {
	t := time.NewTicker(h.Interval)
	defer t.Stop()
	for {
		h.CheckAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// CheckAll checks every service that is not disabled.
func (h *HealthChecker) CheckAll(ctx context.Context) {
	svcs, err := h.Store.ListServices(ctx, store.ServiceFilter{})
	if err != nil {
		if ctx.Err() == nil {
			h.Log.Error("health: listing services", "err", err)
		}
		return
	}
	workers := h.Workers
	if workers <= 0 {
		workers = 8
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, s := range svcs {
		if s.Status == store.StatusDisabled {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(s store.Service) {
			defer func() { <-sem; wg.Done() }()
			h.Check(ctx, s)
		}(s)
	}
	wg.Wait()
}

// CheckSoon checks one service in the background, for example right after
// its health route changed.
func (h *HealthChecker) CheckSoon(s store.Service) {
	if h == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		h.Check(ctx, s)
	}()
}

// Check runs one health check and stores the result.
func (h *HealthChecker) Check(ctx context.Context, s store.Service) store.HealthResult {
	ref := s.Namespace + "/" + s.Alias
	res := store.HealthResult{ServiceID: s.ID, HasRoute: s.HealthURL != ""}
	start := time.Now()
	if !res.HasRoute {
		res.Error = ErrNoHealthRoute
	} else {
		res.StatusCode, res.Error = h.probe(ctx, s)
		res.OK = res.Error == ""
	}
	res.LatencyMS = int(time.Since(start).Milliseconds())

	threshold := h.Threshold
	if threshold <= 0 {
		threshold = 2
	}
	res.Failures = 0
	res.Status = store.HealthAvailable
	if !res.OK {
		res.Failures = s.HealthFailures + 1
		res.Status = s.HealthStatus
		if !res.HasRoute || res.Failures >= threshold || res.Status == "" {
			res.Status = store.HealthUnavailable
		}
	}
	res.Changed = res.Status != s.HealthStatus

	result := "ok"
	switch {
	case !res.HasRoute:
		result = "no_route"
	case !res.OK:
		result = "fail"
	}
	h.Metrics.HealthCheck(ref, string(s.Type), result, res.Status == store.HealthAvailable, time.Since(start))

	if err := h.Store.SaveHealthResult(ctx, res); err != nil && ctx.Err() == nil {
		h.Log.Error("health: saving result", "service", ref, "err", err)
	}
	if res.Changed {
		h.Log.Info("service health changed", "service", ref, "from", s.HealthStatus, "to", res.Status, "error", res.Error)
	} else if !res.OK && res.HasRoute {
		h.Log.Debug("health check failed", "service", ref, "failures", res.Failures, "error", res.Error)
	}
	return res
}

// probe calls the health route; a 2xx answer within the timeout is healthy.
func (h *HealthChecker) probe(ctx context.Context, s store.Service) (int, string) {
	target, err := ResolveHealthURL(s.BaseURL, s.HealthURL)
	if err != nil {
		return 0, err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("User-Agent", "ai-gateway-health/1")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if cred, err := h.Store.GetOutboundCredential(ctx, s.ID); err == nil && h.Sealer != nil {
		if secret, err := h.Sealer.Open(cred.SecretEnc); err == nil {
			switch cred.Kind {
			case store.CredOutboundBearer:
				req.Header.Set("Authorization", "Bearer "+secret)
			case store.CredOutboundHeader:
				if cred.HeaderName != nil {
					req.Header.Set(*cred.HeaderName, secret)
				}
			}
		}
	}
	resp, err := h.HTTP.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, fmt.Sprintf("health route answered %d", resp.StatusCode)
	}
	return resp.StatusCode, ""
}
