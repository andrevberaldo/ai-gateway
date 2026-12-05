package obs

import (
	"log/slog"
	"net/http"
	"time"
)

// Middleware gives every request a request id and a W3C trace context, then
// writes one structured log line and the HTTP metrics when it ends.
//
//   - X-Request-Id: kept when the client sends a valid one, generated otherwise.
//     It is returned in the response and forwarded to upstream services.
//   - traceparent: when the client sends one, the gateway joins that trace;
//     otherwise it starts a new one. The gateway forwards a traceparent whose
//     parent is its own span, so upstream services can continue the trace.
//     The trace id is returned in X-Trace-Id.
//
// The route label is the mux pattern (for example "/s/{ns}/{alias}/mcp"), so
// the metrics do not grow with every path.
func Middleware(log *slog.Logger, m *Metrics, mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		info := Info{RequestID: r.Header.Get(RequestIDHeader)}
		if !ValidRequestID(info.RequestID) {
			info.RequestID = NewRequestID()
		}
		flags := "01"
		if tid, _, f, ok := ParseTraceparent(r.Header.Get(TraceparentHeader)); ok {
			info.TraceID, flags = tid, f
		} else {
			info.TraceID = randomHex(16)
		}
		info.SpanID = randomHex(8)
		r.Header.Set(RequestIDHeader, info.RequestID)
		r.Header.Set(TraceparentHeader, Traceparent(info.TraceID, info.SpanID, flags))
		w.Header().Set(RequestIDHeader, info.RequestID)
		w.Header().Set(TraceIDHeader, info.TraceID)

		_, route := mux.Handler(r)
		if route == "" {
			route = "unmatched"
		}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		m.httpInflight.Inc()
		mux.ServeHTTP(sw, r.WithContext(WithInfo(r.Context(), info)))
		m.httpInflight.Dec()

		elapsed := time.Since(start)
		m.observeHTTP(route, r.Method, sw.status, elapsed)

		level := slog.LevelInfo
		switch {
		case route == "GET /healthz" || route == "GET /metrics":
			level = slog.LevelDebug
		case sw.status >= 500:
			level = slog.LevelWarn
		}
		log.LogAttrs(r.Context(), level, "http",
			slog.String("request_id", info.RequestID),
			slog.String("trace_id", info.TraceID),
			slog.String("method", r.Method),
			slog.String("route", route),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Int64("bytes", sw.bytes),
			slog.Float64("duration_ms", float64(elapsed.Microseconds())/1000),
			slog.String("remote", clientIP(r)),
			slog.String("user_agent", r.UserAgent()),
		)
	})
}

// clientIP prefers the first X-Forwarded-For hop (set by the panel's nginx and Railway's edge).
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		for i := 0; i < len(xff); i++ {
			if xff[i] == ',' {
				return xff[:i]
			}
		}
		return xff
	}
	return r.RemoteAddr
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
	wrote  bool
}

func (s *statusWriter) WriteHeader(c int) {
	if !s.wrote {
		s.status, s.wrote = c, true
	}
	s.ResponseWriter.WriteHeader(c)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.wrote = true
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
