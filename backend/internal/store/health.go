package store

import (
	"context"
	"time"
)

// HealthResult is the outcome of one health check, ready to be stored.
type HealthResult struct {
	ServiceID  string
	HasRoute   bool
	OK         bool
	StatusCode int
	LatencyMS  int
	Error      string
	Failures   int    // consecutive failures after this check
	Status     string // health status after this check
	Changed    bool
}

// SaveHealthResult updates the service's health and, when it has a health
// route, appends the check to its history.
func (q *Queries) SaveHealthResult(ctx context.Context, r HealthResult) error {
	_, err := q.db.Exec(ctx, `UPDATE services SET health_status = $2, health_error = $3, health_failures = $4,
		health_checked_at = now(), health_changed_at = CASE WHEN $5 THEN now() ELSE health_changed_at END
		WHERE id = $1`, r.ServiceID, r.Status, r.Error, r.Failures, r.Changed)
	if err != nil || !r.HasRoute {
		return err
	}
	_, err = q.db.Exec(ctx, `INSERT INTO health_checks (service_id, ok, status_code, latency_ms, error)
		VALUES ($1, $2, $3, $4, $5)`, r.ServiceID, r.OK, r.StatusCode, r.LatencyMS, r.Error)
	return err
}

// ListHealthChecks returns the latest checks of a service, newest first.
func (q *Queries) ListHealthChecks(ctx context.Context, serviceID string, limit int) ([]HealthCheck, error) {
	return many[HealthCheck](q.db.Query(ctx, `SELECT id, service_id, ok, status_code, latency_ms, error, checked_at
		FROM health_checks WHERE service_id = $1 ORDER BY checked_at DESC LIMIT $2`, serviceID, limit))
}

// AvailabilityPoint is one bucket of a service's availability.
type AvailabilityPoint struct {
	T         time.Time `json:"t"`
	Checks    int64     `json:"checks"`
	Failures  int64     `json:"failures"`
	Uptime    *float64  `json:"uptime"` // 0 to 1; null when there was no check
	LatencyMS float64   `json:"latency_ms"`
}

// Availability summarizes a service's health checks in a window.
type Availability struct {
	Checks       int64               `json:"checks"`
	Failures     int64               `json:"failures"`
	Uptime       *float64            `json:"uptime"` // null without checks
	LatencyP50MS float64             `json:"latency_p50_ms"`
	LatencyP95MS float64             `json:"latency_p95_ms"`
	Series       []AvailabilityPoint `json:"series"`
}

func (q *Queries) ServiceAvailability(ctx context.Context, serviceID string, from, to time.Time, bucket time.Duration) (Availability, error) {
	var a Availability
	err := q.db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE NOT ok),
			coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY latency_ms), 0)::float8,
			coalesce(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms), 0)::float8
		FROM health_checks WHERE service_id = $1 AND checked_at >= $2 AND checked_at < $3`,
		serviceID, from, to).Scan(&a.Checks, &a.Failures, &a.LatencyP50MS, &a.LatencyP95MS)
	if err != nil {
		return a, err
	}
	if a.Checks > 0 {
		u := float64(a.Checks-a.Failures) / float64(a.Checks)
		a.Uptime = &u
	}
	rows, err := q.db.Query(ctx, `SELECT date_bin(make_interval(secs => $4), checked_at, $2), count(*),
			count(*) FILTER (WHERE NOT ok), coalesce(avg(latency_ms), 0)::float8
		FROM health_checks WHERE service_id = $1 AND checked_at >= $2 AND checked_at < $3 GROUP BY 1`,
		serviceID, from, to, bucket.Seconds())
	if err != nil {
		return a, err
	}
	defer rows.Close()
	got := map[int64]AvailabilityPoint{}
	for rows.Next() {
		var p AvailabilityPoint
		if err := rows.Scan(&p.T, &p.Checks, &p.Failures, &p.LatencyMS); err != nil {
			return a, err
		}
		got[p.T.Unix()] = p
	}
	if err := rows.Err(); err != nil {
		return a, err
	}
	for t := from; t.Before(to); t = t.Add(bucket) {
		p, ok := got[t.Unix()]
		if !ok {
			p = AvailabilityPoint{}
		}
		p.T = t.UTC()
		if p.Checks > 0 {
			u := float64(p.Checks-p.Failures) / float64(p.Checks)
			p.Uptime = &u
		}
		a.Series = append(a.Series, p)
	}
	return a, nil
}

// DeleteHealthChecksBefore prunes the health check history.
func (q *Queries) DeleteHealthChecksBefore(ctx context.Context, before time.Time) (int64, error) {
	tag, err := q.db.Exec(ctx, `DELETE FROM health_checks WHERE checked_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
