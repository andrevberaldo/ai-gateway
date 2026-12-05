package obs

import (
	"sync"
	"time"
)

// liveWindow is how many one-second buckets each live counter keeps.
const liveWindow = 60

type bucket struct {
	sec    int64
	calls  int
	errors int
}

type ring struct {
	buckets  [liveWindow]bucket
	inflight int
}

func (r *ring) add(sec int64, failed bool) {
	b := &r.buckets[sec%liveWindow]
	if b.sec != sec {
		*b = bucket{sec: sec}
	}
	b.calls++
	if failed {
		b.errors++
	}
}

// LiveRate is the recent traffic of one key.
type LiveRate struct {
	// RPS10s and RPS60s are calls per second over the last 10 and 60 seconds.
	RPS10s float64 `json:"rps_10s"`
	RPS60s float64 `json:"rps_60s"`
	// PeakRPS is the busiest second in the last 60.
	PeakRPS int `json:"peak_rps"`
	// Calls and Errors are counted over the last 60 seconds.
	Calls    int `json:"calls_60s"`
	Errors   int `json:"errors_60s"`
	Inflight int `json:"inflight"`
	// Series has calls per second for the last 60 seconds, oldest first.
	Series []int `json:"series,omitempty"`
}

func (r *ring) rate(now int64, series bool) LiveRate {
	var out LiveRate
	out.Inflight = r.inflight
	var last10 int
	if series {
		out.Series = make([]int, liveWindow)
	}
	// The current second is still filling up, so the window is the 60 seconds before it.
	for i := int64(1); i <= liveWindow; i++ {
		sec := now - i
		b := r.buckets[sec%liveWindow]
		if b.sec != sec {
			continue
		}
		out.Calls += b.calls
		out.Errors += b.errors
		if i <= 10 {
			last10 += b.calls
		}
		if b.calls > out.PeakRPS {
			out.PeakRPS = b.calls
		}
		if series {
			out.Series[liveWindow-i] = b.calls
		}
	}
	out.RPS10s = float64(last10) / 10
	out.RPS60s = float64(out.Calls) / liveWindow
	return out
}

// Live keeps per-second call counts in memory for the last minute, per key
// ("all", "service:<id>", "connection:<id>"). It answers "how many calls per
// second right now" without touching the database. Counts are per gateway
// instance.
type Live struct {
	mu    sync.Mutex
	rings map[string]*ring
	now   func() time.Time
}

func NewLive() *Live { return &Live{rings: map[string]*ring{}, now: time.Now} }

func (l *Live) get(key string) *ring {
	r := l.rings[key]
	if r == nil {
		r = &ring{}
		l.rings[key] = r
	}
	return r
}

// Keys builds the keys a call counts under.
func Keys(serviceID, connectionID string) []string {
	keys := []string{"all", "service:" + serviceID}
	if connectionID != "" {
		keys = append(keys, "connection:"+connectionID)
	}
	return keys
}

// Start counts a call in flight under each key.
func (l *Live) Start(keys []string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		l.get(k).inflight++
	}
}

// Done records a finished call under each key.
func (l *Live) Done(keys []string, failed bool) {
	if l == nil {
		return
	}
	sec := l.now().Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		r := l.get(k)
		r.inflight--
		r.add(sec, failed)
	}
}

// Snapshot returns the live rate of every key; only "all" carries the per-second series.
func (l *Live) Snapshot() map[string]LiveRate {
	now := l.now().Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]LiveRate, len(l.rings))
	for k, r := range l.rings {
		lr := r.rate(now, k == "all")
		if k != "all" && lr.Calls == 0 && lr.Inflight == 0 {
			continue
		}
		out[k] = lr
	}
	if _, ok := out["all"]; !ok {
		out["all"] = (&ring{}).rate(now, true)
	}
	return out
}
