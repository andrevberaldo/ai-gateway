package obs

import (
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Latency buckets in seconds, from 5 ms to 2 minutes (SSE streams last long).
var latencyBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120}

// Metrics are the gateway's Prometheus metrics. Every method is safe on a nil
// *Metrics, so tests and tools can leave it out.
type Metrics struct {
	reg *prometheus.Registry

	httpRequests *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	httpInflight prometheus.Gauge

	proxyRequests *prometheus.CounterVec
	proxyDuration *prometheus.HistogramVec
	proxyTTFB     *prometheus.HistogramVec
	proxyInflight *prometheus.GaugeVec
	proxyBytes    *prometheus.CounterVec
	proxyDenied   *prometheus.CounterVec
	upstreamErrs  *prometheus.CounterVec
	callLogErrs   prometheus.Counter

	serviceUp      *prometheus.GaugeVec
	healthChecks   *prometheus.CounterVec
	healthDuration *prometheus.HistogramVec
}

// NewMetrics creates the metrics in a registry of their own, with the Go
// runtime and process collectors.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	f := func(c prometheus.Collector) { reg.MustRegister(c) }
	m := &Metrics{reg: reg}

	m.httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_http_requests_total", Help: "HTTP requests served, by route pattern, method and status code.",
	}, []string{"route", "method", "code"})
	m.httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gateway_http_request_duration_seconds", Help: "HTTP request duration, by route pattern and method.",
		Buckets: latencyBuckets,
	}, []string{"route", "method"})
	m.httpInflight = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "gateway_http_inflight_requests", Help: "HTTP requests being served right now.",
	})

	proxyLabels := []string{"service", "protocol", "consumer"}
	m.proxyRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_proxy_calls_total",
		Help: "Calls forwarded to services, by service, protocol, consumer and status class (2xx, 4xx, 5xx, error).",
	}, append(proxyLabels, "status"))
	m.proxyDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gateway_proxy_call_duration_seconds", Help: "Total call duration, including streamed responses.",
		Buckets: latencyBuckets,
	}, proxyLabels)
	m.proxyTTFB = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gateway_proxy_time_to_first_byte_seconds", Help: "Time until the service started answering.",
		Buckets: latencyBuckets,
	}, proxyLabels)
	m.proxyInflight = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gateway_proxy_inflight_calls", Help: "Calls in progress (open streams included), by service and protocol.",
	}, []string{"service", "protocol"})
	m.proxyBytes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_proxy_bytes_total", Help: "Bytes through the proxy, by service and direction (in = request, out = response).",
	}, []string{"service", "direction"})
	m.proxyDenied = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_proxy_denied_total",
		Help: "Calls refused before reaching a service, by reason (unauthorized, not_found, consumer_inactive, wrong_protocol, service_unavailable, ...).",
	}, []string{"reason"})
	m.upstreamErrs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_upstream_errors_total", Help: "Calls that failed to reach the service (connection refused, timeout, ...).",
	}, []string{"service"})
	m.callLogErrs = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "gateway_call_log_write_errors_total", Help: "Call log entries that could not be written to Postgres.",
	})

	m.serviceUp = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gateway_service_available", Help: "1 when the service's last health check passed, 0 otherwise.",
	}, []string{"service", "type"})
	m.healthChecks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_health_checks_total", Help: "Health checks run, by service and result (ok, fail, no_route).",
	}, []string{"service", "result"})
	m.healthDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gateway_health_check_duration_seconds", Help: "Health check duration, by service.",
		Buckets: latencyBuckets,
	}, []string{"service"})

	for _, c := range []prometheus.Collector{m.httpRequests, m.httpDuration, m.httpInflight, m.proxyRequests,
		m.proxyDuration, m.proxyTTFB, m.proxyInflight, m.proxyBytes, m.proxyDenied, m.upstreamErrs, m.callLogErrs,
		m.serviceUp, m.healthChecks, m.healthDuration} {
		f(c)
	}
	return m
}

// RegisterPool exports the Postgres pool statistics.
func (m *Metrics) RegisterPool(stat func() *pgxpool.Stat) {
	if m == nil {
		return
	}
	gauge := func(name, help string, v func(s *pgxpool.Stat) float64) {
		m.reg.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help},
			func() float64 { return v(stat()) }))
	}
	gauge("gateway_db_pool_connections", "Open Postgres connections.", func(s *pgxpool.Stat) float64 { return float64(s.TotalConns()) })
	gauge("gateway_db_pool_acquired_connections", "Postgres connections in use.", func(s *pgxpool.Stat) float64 { return float64(s.AcquiredConns()) })
	gauge("gateway_db_pool_idle_connections", "Idle Postgres connections.", func(s *pgxpool.Stat) float64 { return float64(s.IdleConns()) })
	gauge("gateway_db_pool_max_connections", "Pool size limit.", func(s *pgxpool.Stat) float64 { return float64(s.MaxConns()) })
	m.reg.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{
		Name: "gateway_db_pool_acquire_wait_seconds_total", Help: "Time spent waiting for a free Postgres connection.",
	}, func() float64 { return stat().AcquireDuration().Seconds() }))
}

// Handler serves the metrics in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

func (m *Metrics) observeHTTP(route, method string, code int, d time.Duration) {
	if m == nil {
		return
	}
	m.httpRequests.WithLabelValues(route, method, strconv.Itoa(code)).Inc()
	m.httpDuration.WithLabelValues(route, method).Observe(d.Seconds())
}

// StatusClass groups a status code for metrics: 2xx, 3xx, 4xx, 5xx, or
// "error" when the service could not be reached.
func StatusClass(code int, failed bool) string {
	if failed {
		return "error"
	}
	switch {
	case code >= 500:
		return "5xx"
	case code >= 400:
		return "4xx"
	case code >= 300:
		return "3xx"
	}
	return "2xx"
}

// ProxyCall describes one forwarded call, for ProxyStart and ProxyDone.
type ProxyCall struct {
	Service, Protocol, Consumer string
	Status                      int
	UpstreamFailed              bool
	Duration, TTFB              time.Duration
	BytesIn, BytesOut           int64
}

// ProxyStart counts a call in flight; call ProxyDone when it ends.
func (m *Metrics) ProxyStart(service, protocol string) {
	if m == nil {
		return
	}
	m.proxyInflight.WithLabelValues(service, protocol).Inc()
}

func (m *Metrics) ProxyDone(c ProxyCall) {
	if m == nil {
		return
	}
	m.proxyInflight.WithLabelValues(c.Service, c.Protocol).Dec()
	m.proxyRequests.WithLabelValues(c.Service, c.Protocol, c.Consumer, StatusClass(c.Status, c.UpstreamFailed)).Inc()
	m.proxyDuration.WithLabelValues(c.Service, c.Protocol, c.Consumer).Observe(c.Duration.Seconds())
	m.proxyTTFB.WithLabelValues(c.Service, c.Protocol, c.Consumer).Observe(c.TTFB.Seconds())
	m.proxyBytes.WithLabelValues(c.Service, "in").Add(float64(c.BytesIn))
	m.proxyBytes.WithLabelValues(c.Service, "out").Add(float64(c.BytesOut))
	if c.UpstreamFailed {
		m.upstreamErrs.WithLabelValues(c.Service).Inc()
	}
}

// ProxyDenied counts a call refused before it reached a service.
func (m *Metrics) ProxyDenied(reason string) {
	if m == nil {
		return
	}
	m.proxyDenied.WithLabelValues(reason).Inc()
}

// CallLogError counts a call log write that failed.
func (m *Metrics) CallLogError() {
	if m == nil {
		return
	}
	m.callLogErrs.Inc()
}

// HealthCheck records a health check result ("ok", "fail" or "no_route") and
// whether the service is available after it.
func (m *Metrics) HealthCheck(service, typ, result string, available bool, d time.Duration) {
	if m == nil {
		return
	}
	up := 0.0
	if available {
		up = 1
	}
	m.serviceUp.WithLabelValues(service, typ).Set(up)
	m.healthChecks.WithLabelValues(service, result).Inc()
	if result != "no_route" {
		m.healthDuration.WithLabelValues(service).Observe(d.Seconds())
	}
}

// ForgetService drops the per-service health gauge (for example after a removal).
func (m *Metrics) ForgetService(service, typ string) {
	if m == nil {
		return
	}
	m.serviceUp.DeleteLabelValues(service, typ)
}
