package obs

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTraceparent(t *testing.T) {
	tid, pid, flags, ok := ParseTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	if !ok || tid != "4bf92f3577b34da6a3ce929d0e0e4736" || pid != "00f067aa0ba902b7" || flags != "01" {
		t.Fatalf("got %q %q %q %v", tid, pid, flags, ok)
	}
	for _, bad := range []string{
		"", "garbage",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01", // zero trace id
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01", // zero parent id
		"ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", // invalid version
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01", // uppercase
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra",
	} {
		if _, _, _, ok := ParseTraceparent(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	// A future version may carry more fields.
	if _, _, _, ok := ParseTraceparent("01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra"); !ok {
		t.Error("rejected a future version")
	}
}

func TestValidRequestID(t *testing.T) {
	if !ValidRequestID("abc-123") || ValidRequestID("") || ValidRequestID("has space") || ValidRequestID(strings.Repeat("a", 129)) {
		t.Error("unexpected validation result")
	}
}

func TestMiddlewarePropagatesIDs(t *testing.T) {
	var seenReq, seenTP string
	var ctxInfo Info
	mux := http.NewServeMux()
	mux.HandleFunc("GET /x/{id}", func(w http.ResponseWriter, r *http.Request) {
		seenReq, seenTP = r.Header.Get(RequestIDHeader), r.Header.Get(TraceparentHeader)
		ctxInfo = FromContext(r.Context())
		w.WriteHeader(201)
	})
	m := NewMetrics()
	h := Middleware(slog.New(slog.DiscardHandler), m, mux)

	// Incoming ids are kept and the gateway becomes the parent span.
	req := httptest.NewRequest("GET", "/x/1", nil)
	req.Header.Set(RequestIDHeader, "client-req-1")
	req.Header.Set(TraceparentHeader, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 201 || rec.Header().Get(RequestIDHeader) != "client-req-1" ||
		rec.Header().Get(TraceIDHeader) != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("response: %d %v", rec.Code, rec.Header())
	}
	if seenReq != "client-req-1" || ctxInfo.RequestID != "client-req-1" {
		t.Errorf("request id = %q / %q", seenReq, ctxInfo.RequestID)
	}
	tid, pid, _, ok := ParseTraceparent(seenTP)
	if !ok || tid != "4bf92f3577b34da6a3ce929d0e0e4736" || pid == "00f067aa0ba902b7" || pid != ctxInfo.SpanID {
		t.Errorf("forwarded traceparent = %q (span %q)", seenTP, ctxInfo.SpanID)
	}

	// Without ids, new ones are generated.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/x/2", nil))
	if len(rec.Header().Get(RequestIDHeader)) != 32 || len(rec.Header().Get(TraceIDHeader)) != 32 {
		t.Errorf("generated ids: %v", rec.Header())
	}

	// The route label is the pattern, not the path.
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `gateway_http_requests_total{code="201",method="GET",route="GET /x/{id}"} 2`) {
		t.Errorf("metrics output misses the route counter:\n%s", body)
	}
}

func TestLiveRates(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewLive()
	l.now = func() time.Time { return now }
	keys := Keys("svc", "conn")
	// 5 calls a second for the 10 seconds before now, one failing each second.
	for s := 10; s >= 1; s-- {
		now = time.Unix(1_000_000-int64(s), 0)
		for i := 0; i < 5; i++ {
			l.Start(keys)
			l.Done(keys, i == 0)
		}
	}
	l.Start(Keys("svc", "")) // one call still open
	now = time.Unix(1_000_000, 0)
	snap := l.Snapshot()
	all := snap["all"]
	if all.RPS10s != 5 || all.Calls != 50 || all.Errors != 10 || all.PeakRPS != 5 || all.Inflight != 1 {
		t.Errorf("all = %+v", all)
	}
	if len(all.Series) != liveWindow || all.Series[liveWindow-1] != 5 || all.Series[0] != 0 {
		t.Errorf("series = %v", all.Series)
	}
	if c := snap["connection:conn"]; c.Calls != 50 || c.Inflight != 0 || c.Series != nil {
		t.Errorf("connection = %+v", c)
	}
	// A minute later everything has aged out, but the open call is still counted.
	now = now.Add(2 * time.Minute)
	snap = l.Snapshot()
	if snap["all"].Calls != 0 || snap["service:svc"].Inflight != 1 {
		t.Errorf("after a minute: %+v", snap)
	}
	if _, ok := snap["connection:conn"]; ok {
		t.Error("idle keys should be left out")
	}
}
