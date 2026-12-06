package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// openTestDB uses TEST_DATABASE_URL; the test is skipped without it.
func openTestDB(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, url, os.Getenv("TEST_DATABASE_SCHEMA"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStats(t *testing.T) {
	s := openTestDB(t)
	ctx := context.Background()
	svcA, svcB, consumer, conn := NewID(), NewID(), NewID(), NewID()
	base := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	insert := func(at time.Time, svc string, status, latency int, upstreamErr string) {
		t.Helper()
		_, err := s.pool.Exec(ctx, `INSERT INTO call_log (connection_id, consumer_kind, consumer_id, target_service_id,
			protocol, method, status_code, latency_ms, ttfb_ms, bytes_in, bytes_out, error, created_at)
			VALUES ($1, 'client', $2, $3, 'rest', 'GET /x', $4, $5, $5, 10, 100, $6, $7)`,
			conn, consumer, svc, status, latency, upstreamErr, at)
		if err != nil {
			t.Fatal(err)
		}
	}
	// Service A: 100 calls in one second at minute 1, latencies 1..100 ms, 5 of them 500.
	for i := 1; i <= 100; i++ {
		status := 200
		if i > 95 {
			status = 500
		}
		insert(base.Add(time.Minute), svcA, status, i, "")
	}
	// Service B: 10 calls at minute 5, one upstream failure.
	for i := 0; i < 10; i++ {
		errText := ""
		if i == 0 {
			errText = "connection refused"
		}
		insert(base.Add(5*time.Minute+time.Duration(i)*time.Second), svcB, 200, 50, errText)
	}

	f := StatsFilter{From: base, To: base.Add(10 * time.Minute), ConsumerID: consumer}
	sum, err := s.StatsSummary(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Calls != 110 || sum.Errors != 6 || sum.ServerErrors != 6 || sum.RPSPeak != 100 || sum.Services != 2 ||
		sum.BytesIn != 1100 || sum.BytesOut != 11000 {
		t.Errorf("summary = %+v", sum)
	}
	if sum.Latency.Max != 100 || sum.Latency.P99 < 90 || sum.Latency.P50 <= 0 {
		t.Errorf("latency = %+v", sum.Latency)
	}

	series, err := s.StatsSeries(ctx, f, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != 10 || series[1].Calls != 100 || series[5].Calls != 10 || series[0].Calls != 0 || series[1].Errors != 5 {
		t.Errorf("series = %+v", series)
	}
	if series[1].Latency.P50 != 50.5 {
		t.Errorf("p50 of minute 1 = %v", series[1].Latency.P50)
	}

	bySvc, err := s.StatsByService(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(bySvc) != 2 || bySvc[0].ServiceID != svcA || bySvc[0].Calls != 100 || bySvc[1].Errors != 1 {
		t.Errorf("by service = %+v", bySvc)
	}
	byConn, err := s.StatsByConnection(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(byConn) != 2 || byConn[0].ConnectionID != conn {
		t.Errorf("by connection = %+v", byConn)
	}
	codes, err := s.StatsStatusCodes(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 3 {
		t.Errorf("status codes = %+v", codes)
	}

	// Filtering by service narrows everything.
	f.ServiceID = svcB
	if sum, err = s.StatsSummary(ctx, f); err != nil || sum.Calls != 10 || sum.Errors != 1 {
		t.Errorf("filtered summary = %+v, %v", sum, err)
	}

	// Retention.
	n, err := s.DeleteCallsBefore(ctx, base.Add(2*time.Minute))
	if err != nil || n < 100 {
		t.Errorf("deleted %d, %v", n, err)
	}
}

func TestHealthHistory(t *testing.T) {
	s := openTestDB(t)
	ctx := context.Background()
	handle := "h" + NewID()[:8]
	u, err := s.CreateUser(ctx, handle+"@example.com", handle, "x", "user")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := s.CreateService(ctx, NewService{Namespace: handle, Alias: "svc", Type: TypeREST, Name: "svc",
		BaseURL: "https://" + handle + ".example", OwnerUserID: u.ID, Status: StatusActive, HealthURL: "/healthz"})
	if err != nil {
		t.Fatal(err)
	}
	if svc.HealthStatus != HealthUnavailable || svc.HealthURL != "/healthz" {
		t.Fatalf("new service health = %q %q", svc.HealthStatus, svc.HealthURL)
	}
	for i := 0; i < 4; i++ {
		ok := i != 2
		res := HealthResult{ServiceID: svc.ID, HasRoute: true, OK: ok, StatusCode: 200, LatencyMS: 10, Status: HealthAvailable, Changed: i == 0}
		if !ok {
			res.StatusCode, res.Error, res.Failures = 500, "boom", 1
		}
		if err := s.SaveHealthResult(ctx, res); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.GetService(ctx, svc.ID)
	if err != nil || got.HealthStatus != HealthAvailable || got.HealthCheckedAt == nil || got.HealthChangedAt == nil {
		t.Fatalf("service after checks: %+v, %v", got, err)
	}
	now := time.Now()
	a, err := s.ServiceAvailability(ctx, svc.ID, now.Add(-time.Hour), now.Add(time.Minute), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if a.Checks != 4 || a.Failures != 1 || a.Uptime == nil || *a.Uptime != 0.75 || len(a.Series) != 61 {
		t.Errorf("availability = %+v", a)
	}
	recent, err := s.ListHealthChecks(ctx, svc.ID, 2)
	if err != nil || len(recent) != 2 {
		t.Errorf("recent = %+v, %v", recent, err)
	}
	if _, err := s.ListReachable(ctx, "client", NewID(), ""); err != nil {
		t.Errorf("ListReachable: %v", err)
	}
}
