package store

import (
	"context"
	"time"
)

// StatsFilter selects the calls the aggregations cover.
type StatsFilter struct {
	From, To     time.Time
	ServiceID    string // target service
	ConsumerID   string // calling agent or client
	ConnectionID string
}

const failedExpr = `(status_code >= 400 OR error <> '')`

// statsWhere uses $1..$5: from, to, service, consumer, connection.
const statsWhere = `created_at >= $1 AND created_at < $2
	AND ($3 = '' OR target_service_id::text = $3)
	AND ($4 = '' OR consumer_id::text = $4)
	AND ($5 = '' OR connection_id::text = $5)`

func (f StatsFilter) args(extra ...any) []any {
	return append([]any{f.From, f.To, f.ServiceID, f.ConsumerID, f.ConnectionID}, extra...)
}

// Latency holds latency percentiles in milliseconds.
type Latency struct {
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
	Avg float64 `json:"avg"`
	Max float64 `json:"max"`
}

const latencyCols = `coalesce(percentile_cont(ARRAY[0.5, 0.95, 0.99]) WITHIN GROUP (ORDER BY latency_ms), ARRAY[0, 0, 0]::float8[]),
	coalesce(avg(latency_ms), 0)::float8, coalesce(max(latency_ms), 0)::float8`

// pcts is only a scan target; see fill.
type latencyScan struct {
	Latency
	pcts []float64
}

func (l *latencyScan) dest() []any { return []any{&l.pcts, &l.Avg, &l.Max} }
func (l *latencyScan) fill() Latency {
	if len(l.pcts) == 3 {
		l.P50, l.P95, l.P99 = l.pcts[0], l.pcts[1], l.pcts[2]
	}
	return l.Latency
}

// StatsSummary aggregates every call in the window.
type StatsSummary struct {
	Calls        int64   `json:"calls"`
	Errors       int64   `json:"errors"`        // status >= 400 or upstream failure
	ServerErrors int64   `json:"server_errors"` // status >= 500 or upstream failure
	ErrorRate    float64 `json:"error_rate"`    // 0 to 1
	RPSAvg       float64 `json:"rps_avg"`
	RPSPeak      int64   `json:"rps_peak"` // busiest second
	Latency      Latency `json:"latency_ms"`
	TTFBP95      float64 `json:"ttfb_p95_ms"`
	BytesIn      int64   `json:"bytes_in"`
	BytesOut     int64   `json:"bytes_out"`
	Consumers    int64   `json:"consumers"`
	Services     int64   `json:"services"`
}

func (q *Queries) StatsSummary(ctx context.Context, f StatsFilter) (StatsSummary, error) {
	var s StatsSummary
	var l latencyScan
	dest := append([]any{&s.Calls, &s.Errors, &s.ServerErrors}, l.dest()...)
	dest = append(dest, &s.TTFBP95, &s.BytesIn, &s.BytesOut, &s.Consumers, &s.Services)
	err := q.db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+failedExpr+`),
			count(*) FILTER (WHERE status_code >= 500 OR error <> ''),
			`+latencyCols+`,
			coalesce(percentile_cont(0.95) WITHIN GROUP (ORDER BY ttfb_ms), 0)::float8,
			coalesce(sum(bytes_in), 0)::bigint, coalesce(sum(bytes_out), 0)::bigint,
			count(DISTINCT consumer_id), count(DISTINCT target_service_id)
		FROM call_log WHERE `+statsWhere, f.args()...).Scan(dest...)
	if err != nil {
		return s, err
	}
	s.Latency = l.fill()
	if s.Calls > 0 {
		s.ErrorRate = float64(s.Errors) / float64(s.Calls)
	}
	if secs := f.To.Sub(f.From).Seconds(); secs > 0 {
		s.RPSAvg = float64(s.Calls) / secs
	}
	err = q.db.QueryRow(ctx, `SELECT coalesce(max(n), 0) FROM (
			SELECT count(*) AS n FROM call_log WHERE `+statsWhere+` GROUP BY date_trunc('second', created_at)) s`,
		f.args()...).Scan(&s.RPSPeak)
	return s, err
}

// StatsPoint is one time bucket of the series.
type StatsPoint struct {
	T       time.Time `json:"t"`
	Calls   int64     `json:"calls"`
	Errors  int64     `json:"errors"`
	RPS     float64   `json:"rps"`
	Latency Latency   `json:"latency_ms"`
}

// StatsSeries buckets the window; empty buckets are filled with zeros.
func (q *Queries) StatsSeries(ctx context.Context, f StatsFilter, bucket time.Duration) ([]StatsPoint, error) {
	rows, err := q.db.Query(ctx, `SELECT date_bin(make_interval(secs => $6), created_at, $1) AS t,
			count(*), count(*) FILTER (WHERE `+failedExpr+`), `+latencyCols+`
		FROM call_log WHERE `+statsWhere+` GROUP BY 1 ORDER BY 1`, f.args(bucket.Seconds())...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	got := map[int64]StatsPoint{}
	for rows.Next() {
		var p StatsPoint
		var l latencyScan
		if err := rows.Scan(append([]any{&p.T, &p.Calls, &p.Errors}, l.dest()...)...); err != nil {
			return nil, err
		}
		p.Latency = l.fill()
		got[p.T.Unix()] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []StatsPoint
	for t := f.From; t.Before(f.To); t = t.Add(bucket) {
		p, ok := got[t.Unix()]
		if !ok {
			p = StatsPoint{T: t}
		}
		p.T = p.T.UTC()
		p.RPS = float64(p.Calls) / bucket.Seconds()
		out = append(out, p)
	}
	return out, nil
}

// StatusCount counts calls by status code; code 0 with upstream=true means the service could not be reached.
type StatusCount struct {
	Code     int   `json:"code"`
	Upstream bool  `json:"upstream_error"`
	Calls    int64 `json:"calls"`
}

func (q *Queries) StatsStatusCodes(ctx context.Context, f StatsFilter) ([]StatusCount, error) {
	rows, err := q.db.Query(ctx, `SELECT status_code, error <> '' AS upstream, count(*)
		FROM call_log WHERE `+statsWhere+` GROUP BY 1, 2 ORDER BY 3 DESC`, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusCount{}
	for rows.Next() {
		var s StatusCount
		if err := rows.Scan(&s.Code, &s.Upstream, &s.Calls); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GroupStats aggregates the calls of one group (service, connection or method).
type GroupStats struct {
	Calls      int64     `json:"calls"`
	Errors     int64     `json:"errors"`
	ErrorRate  float64   `json:"error_rate"`
	RPS        float64   `json:"rps"`
	Latency    Latency   `json:"latency_ms"`
	LastCallAt time.Time `json:"last_call_at"`
}

func (g *GroupStats) finish(f StatsFilter) {
	if g.Calls > 0 {
		g.ErrorRate = float64(g.Errors) / float64(g.Calls)
	}
	if secs := f.To.Sub(f.From).Seconds(); secs > 0 {
		g.RPS = float64(g.Calls) / secs
	}
}

const groupCols = `count(*), count(*) FILTER (WHERE ` + failedExpr + `), ` + latencyCols + `, max(created_at)`

func (g *GroupStats) dest(l *latencyScan) []any {
	return append(append([]any{&g.Calls, &g.Errors}, l.dest()...), &g.LastCallAt)
}

type ServiceStats struct {
	ServiceID string `json:"service_id"`
	GroupStats
}

func (q *Queries) StatsByService(ctx context.Context, f StatsFilter) ([]ServiceStats, error) {
	rows, err := q.db.Query(ctx, `SELECT target_service_id::text, `+groupCols+`
		FROM call_log WHERE `+statsWhere+` GROUP BY 1 ORDER BY 2 DESC LIMIT 100`, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServiceStats{}
	for rows.Next() {
		var s ServiceStats
		var l latencyScan
		if err := rows.Scan(append([]any{&s.ServiceID}, s.dest(&l)...)...); err != nil {
			return nil, err
		}
		s.Latency = l.fill()
		s.finish(f)
		out = append(out, s)
	}
	return out, rows.Err()
}

type ConnectionStats struct {
	ConnectionID    string `json:"connection_id"`
	ConsumerKind    string `json:"consumer_kind"`
	ConsumerID      string `json:"consumer_id"`
	TargetServiceID string `json:"target_service_id"`
	GroupStats
}

func (q *Queries) StatsByConnection(ctx context.Context, f StatsFilter) ([]ConnectionStats, error) {
	rows, err := q.db.Query(ctx, `SELECT connection_id::text, consumer_kind, consumer_id::text, target_service_id::text,
			`+groupCols+`
		FROM call_log WHERE `+statsWhere+` AND connection_id IS NOT NULL
		GROUP BY 1, 2, 3, 4 ORDER BY 5 DESC LIMIT 100`, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConnectionStats{}
	for rows.Next() {
		var s ConnectionStats
		var l latencyScan
		if err := rows.Scan(append([]any{&s.ConnectionID, &s.ConsumerKind, &s.ConsumerID, &s.TargetServiceID},
			s.dest(&l)...)...); err != nil {
			return nil, err
		}
		s.Latency = l.fill()
		s.finish(f)
		out = append(out, s)
	}
	return out, rows.Err()
}

type MethodStats struct {
	Protocol string `json:"protocol"`
	Method   string `json:"method"`
	GroupStats
}

func (q *Queries) StatsByMethod(ctx context.Context, f StatsFilter) ([]MethodStats, error) {
	rows, err := q.db.Query(ctx, `SELECT protocol, method, `+groupCols+`
		FROM call_log WHERE `+statsWhere+` GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 25`, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MethodStats{}
	for rows.Next() {
		var s MethodStats
		var l latencyScan
		if err := rows.Scan(append([]any{&s.Protocol, &s.Method}, s.dest(&l)...)...); err != nil {
			return nil, err
		}
		s.Latency = l.fill()
		s.finish(f)
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteCallsBefore removes old call log rows in batches and returns how many it deleted.
func (q *Queries) DeleteCallsBefore(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	for {
		tag, err := q.db.Exec(ctx, `DELETE FROM call_log WHERE id IN (
			SELECT id FROM call_log WHERE created_at < $1 ORDER BY id LIMIT 5000)`, before)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < 5000 {
			return total, nil
		}
	}
}
