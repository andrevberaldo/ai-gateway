package api

import (
	"net/http"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

type healthResponse struct {
	ServiceID    string              `json:"service_id"`
	HealthURL    string              `json:"health_url"`
	ResolvedURL  string              `json:"resolved_url"`
	Status       string              `json:"status"`
	Error        string              `json:"error"`
	Failures     int                 `json:"failures"`
	CheckedAt    *time.Time          `json:"checked_at"`
	ChangedAt    *time.Time          `json:"changed_at"`
	Range        string              `json:"range"`
	From         time.Time           `json:"from"`
	To           time.Time           `json:"to"`
	BucketSecs   int                 `json:"bucket_seconds"`
	Availability store.Availability  `json:"availability"`
	Recent       []store.HealthCheck `json:"recent"`
}

// serviceHealth is the current health, the availability over a window and the latest checks.
//
//	GET /api/v1/services/{id}/health?range=24h
func (a *API) serviceHealth(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	rangeKey := r.URL.Query().Get("range")
	if rangeKey == "" {
		rangeKey = "24h"
	}
	from, to, bucket, ok := StatsWindow(rangeKey, time.Now())
	if !ok {
		return httpx.BadRequest("range must be one of 15m, 1h, 6h, 24h, 7d, 30d")
	}
	res := healthResponse{
		ServiceID: svc.ID, HealthURL: svc.HealthURL, Status: svc.HealthStatus, Error: svc.HealthError,
		Failures: svc.HealthFailures, CheckedAt: svc.HealthCheckedAt, ChangedAt: svc.HealthChangedAt,
		Range: rangeKey, From: from, To: to, BucketSecs: int(bucket.Seconds()),
	}
	res.ResolvedURL, _ = registry.ResolveHealthURL(svc.BaseURL, svc.HealthURL)
	if res.Availability, err = a.Store.ServiceAvailability(r.Context(), svc.ID, from, to, bucket); err != nil {
		return err
	}
	if res.Recent, err = a.Store.ListHealthChecks(r.Context(), svc.ID, 20); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

// checkServiceHealth runs a health check now and returns the service afterwards.
func (a *API) checkServiceHealth(w http.ResponseWriter, r *http.Request, u *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	if !canManage(u, svc.OwnerUserID) {
		return httpx.ErrForbidden
	}
	if a.Health == nil {
		return httpx.NewError(http.StatusServiceUnavailable, "health_disabled", "health checks are not running")
	}
	a.Health.Check(r.Context(), svc)
	out, err := a.Store.GetService(r.Context(), svc.ID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}
