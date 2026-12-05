// Package obs holds the gateway's observability: request ids and W3C trace
// context, structured request logs, Prometheus metrics and live call rates.
package obs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"strings"
)

// Header names.
const (
	RequestIDHeader   = "X-Request-Id"
	TraceIDHeader     = "X-Trace-Id"
	TraceparentHeader = "Traceparent"
)

// Info is what the middleware knows about a request, stored in its context.
type Info struct {
	RequestID string
	TraceID   string
	SpanID    string
}

type infoKey struct{}

// FromContext returns the request info, or a zero value outside a request.
func FromContext(ctx context.Context) Info {
	i, _ := ctx.Value(infoKey{}).(Info)
	return i
}

// WithInfo stores the request info in the context.
func WithInfo(ctx context.Context, i Info) context.Context {
	return context.WithValue(ctx, infoKey{}, i)
}

// Logger returns log with the request and trace ids of ctx, when there are any.
func Logger(ctx context.Context, log *slog.Logger) *slog.Logger {
	i := FromContext(ctx)
	if i.RequestID == "" {
		return log
	}
	return log.With("request_id", i.RequestID, "trace_id", i.TraceID)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// NewRequestID returns a random 128-bit id in hex.
func NewRequestID() string { return randomHex(16) }

// ValidRequestID accepts ids a client sends: 1 to 128 visible ASCII characters.
func ValidRequestID(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// ParseTraceparent reads a W3C traceparent header (version 00):
// "00-<32 hex trace id>-<16 hex parent id>-<2 hex flags>".
func ParseTraceparent(h string) (traceID, parentID, flags string, ok bool) {
	parts := strings.Split(strings.TrimSpace(h), "-")
	if len(parts) < 4 || len(parts[0]) != 2 || parts[0] == "ff" {
		return "", "", "", false
	}
	traceID, parentID, flags = parts[1], parts[2], parts[3]
	if !isHex(parts[0]) || len(traceID) != 32 || !isHex(traceID) || allZero(traceID) ||
		len(parentID) != 16 || !isHex(parentID) || allZero(parentID) || len(flags) != 2 || !isHex(flags) {
		return "", "", "", false
	}
	if parts[0] == "00" && len(parts) != 4 {
		return "", "", "", false
	}
	return traceID, parentID, flags, true
}

// Traceparent formats a version 00 traceparent header.
func Traceparent(traceID, spanID, flags string) string {
	return "00-" + traceID + "-" + spanID + "-" + flags
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func allZero(s string) bool { return strings.Trim(s, "0") == "" }
