package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// statsRange is a time window the panel can ask for, with its series bucket.
type statsRange struct {
	span, bucket time.Duration
}

var statsRanges = map[string]statsRange{
	"15m": {15 * time.Minute, 15 * time.Second},
	"1h":  {time.Hour, time.Minute},
	"6h":  {6 * time.Hour, 5 * time.Minute},
	"24h": {24 * time.Hour, 15 * time.Minute},
	"7d":  {7 * 24 * time.Hour, time.Hour},
	"30d": {30 * 24 * time.Hour, 6 * time.Hour},
}

// StatsWindow aligns a range to its bucket: the window ends at the end of the
// current bucket, so the last point of the series is the one filling up.
func StatsWindow(rangeKey string, now time.Time) (from, to time.Time, bucket time.Duration, ok bool) {
	r, ok := statsRanges[rangeKey]
	if !ok {
		return from, to, 0, false
	}
	to = now.UTC().Truncate(r.bucket).Add(r.bucket)
	return to.Add(-r.span), to, r.bucket, true
}

type statsResponse struct {
	Range         string                  `json:"range"`
	From          time.Time               `json:"from"`
	To            time.Time               `json:"to"`
	BucketSeconds int                     `json:"bucket_seconds"`
	Summary       store.StatsSummary      `json:"summary"`
	Previous      store.StatsSummary      `json:"previous"` // the window right before, for trends
	Series        []store.StatsPoint      `json:"series"`
	StatusCodes   []store.StatusCount     `json:"status_codes"`
	ByService     []store.ServiceStats    `json:"by_service"`
	ByConnection  []store.ConnectionStats `json:"by_connection"`
	ByMethod      []store.MethodStats     `json:"by_method"`
}

// stats aggregates the call log over a window: totals, calls per second,
// latency percentiles, error rate, a time series and breakdowns by service,
// connection, method and status code.
//
//	GET /api/v1/stats?range=1h&service_id=&consumer_id=&connection_id=
func (a *API) stats(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	q := r.URL.Query()
	rangeKey := q.Get("range")
	if rangeKey == "" {
		rangeKey = "1h"
	}
	from, to, bucket, ok := StatsWindow(rangeKey, time.Now())
	if !ok {
		return httpx.BadRequest("range must be one of 15m, 1h, 6h, 24h, 7d, 30d")
	}
	f := store.StatsFilter{From: from, To: to, ServiceID: q.Get("service_id"),
		ConsumerID: q.Get("consumer_id"), ConnectionID: q.Get("connection_id")}
	for _, id := range []string{f.ServiceID, f.ConsumerID, f.ConnectionID} {
		if id != "" && !looksLikeUUID(id) {
			return httpx.BadRequest("ids must be UUIDs")
		}
	}
	ctx := r.Context()
	res := statsResponse{Range: rangeKey, From: from, To: to, BucketSeconds: int(bucket.Seconds())}
	var err error
	if res.Summary, err = a.Store.StatsSummary(ctx, f); err != nil {
		return err
	}
	prev := f
	prev.From, prev.To = from.Add(-to.Sub(from)), from
	if res.Previous, err = a.Store.StatsSummary(ctx, prev); err != nil {
		return err
	}
	if res.Series, err = a.Store.StatsSeries(ctx, f, bucket); err != nil {
		return err
	}
	if res.StatusCodes, err = a.Store.StatsStatusCodes(ctx, f); err != nil {
		return err
	}
	if res.ByService, err = a.Store.StatsByService(ctx, f); err != nil {
		return err
	}
	if res.ByConnection, err = a.Store.StatsByConnection(ctx, f); err != nil {
		return err
	}
	if res.ByMethod, err = a.Store.StatsByMethod(ctx, f); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

type liveResponse struct {
	At          time.Time               `json:"at"`
	All         obs.LiveRate            `json:"all"`
	Services    map[string]obs.LiveRate `json:"services"`
	Connections map[string]obs.LiveRate `json:"connections"`
}

// liveStats is the traffic of the last minute, kept in memory by the proxy:
// calls per second, in-flight calls and errors, overall and per service and connection.
func (a *API) liveStats(w http.ResponseWriter, _ *http.Request, _ *store.User) error {
	res := liveResponse{At: time.Now().UTC(), Services: map[string]obs.LiveRate{}, Connections: map[string]obs.LiveRate{}}
	if a.Live != nil {
		for k, v := range a.Live.Snapshot() {
			switch {
			case k == "all":
				res.All = v
			case strings.HasPrefix(k, "service:"):
				res.Services[strings.TrimPrefix(k, "service:")] = v
			case strings.HasPrefix(k, "connection:"):
				res.Connections[strings.TrimPrefix(k, "connection:")] = v
			}
		}
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'):
			return false
		}
	}
	return true
}
