// Package proxy forwards calls from consumers (agents and external clients)
// to registered services, checking the connection on every request.
//
// Routes served, all under /s/{ns}/{alias}/:
//
//	GET  .well-known/agent-card.json  the agent's virtual card (a2a type)
//	POST a2a                          A2A JSON-RPC v1.0, including SSE streaming
//	*    mcp                          MCP Streamable HTTP (2026-07-28 and 2025-11-25); for an
//	                                  a2a agent with mcp_export, the MCP facade (bridge.go)
//	*    rest/{path...}               reverse proxy to the REST API
//
// The proxy is transparent: it does not deserialize traffic, it only reads the
// JSON-RPC method for the log. That keeps SSE streaming and MCP sessions intact.
package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// CallerHeader carries the caller's ns/alias to the upstream.
const CallerHeader = "X-Gateway-Caller"

// APIKeyHeader is where a consumer can send its key (an alternative to Bearer).
const APIKeyHeader = "X-API-Key"

// Store is the subset of the database the proxy uses.
type Store interface {
	GetInboundKeyByPrefix(ctx context.Context, prefix string) (store.Credential, error)
	ResolveConsumer(ctx context.Context, ownerKind, ownerID string) (store.Consumer, string, error)
	GetServiceByName(ctx context.Context, ns, alias string) (store.Service, error)
	FindActiveConnection(ctx context.Context, kind, consumerID, targetID string) (string, error)
	GetCurrentDescriptor(ctx context.Context, serviceID string) (store.Descriptor, error)
	GetOutboundCredential(ctx context.Context, serviceID string) (store.Credential, error)
	InsertCall(ctx context.Context, c store.CallLog) error
}

type Proxy struct {
	Store     Store
	Sealer    *auth.Sealer
	Transport http.RoundTripper
	PublicURL string
	Log       *slog.Logger
	// Metrics and Live are optional; both are nil-safe.
	Metrics *obs.Metrics
	Live    *obs.Live
	// RetryAfter is sent with the 503 for services that are unavailable
	// (usually the health check interval).
	RetryAfter time.Duration
}

// CodeUnavailableHealth is the error code of calls refused because the
// service's health check is not passing.
const CodeUnavailableHealth = "service_unavailable_health"

// Authenticate resolves the consumer from its API key.
func (p *Proxy) Authenticate(r *http.Request) (store.Consumer, error) {
	key := r.Header.Get(APIKeyHeader)
	if key == "" {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			key = strings.TrimPrefix(h, "Bearer ")
		}
	}
	prefix, ok := auth.ParseAPIKey(key)
	if !ok {
		return store.Consumer{}, httpx.ErrUnauthorized
	}
	cred, err := p.Store.GetInboundKeyByPrefix(r.Context(), prefix)
	if errors.Is(err, store.ErrNotFound) {
		return store.Consumer{}, httpx.ErrUnauthorized
	}
	if err != nil {
		return store.Consumer{}, err
	}
	if cred.SecretHash == nil || !auth.EqualHash(*cred.SecretHash, auth.HashToken(key)) {
		return store.Consumer{}, httpx.ErrUnauthorized
	}
	c, status, err := p.Store.ResolveConsumer(r.Context(), cred.OwnerKind, cred.OwnerID)
	if err != nil {
		return c, httpx.ErrUnauthorized
	}
	if status != store.StatusActive && status != store.StatusUnhealthy {
		return c, httpx.NewError(http.StatusForbidden, "consumer_inactive", "consumer is pending or disabled")
	}
	return c, nil
}

// target resolves the service from the path and checks the connection.
func (p *Proxy) target(r *http.Request, want store.ServiceType) (store.Consumer, store.Service, string, error) {
	consumer, err := p.Authenticate(r)
	if err != nil {
		return consumer, store.Service{}, "", err
	}
	svc, err := p.Store.GetServiceByName(r.Context(), r.PathValue("ns"), r.PathValue("alias"))
	if errors.Is(err, store.ErrNotFound) {
		return consumer, svc, "", httpx.ErrNotFound
	}
	if err != nil {
		return consumer, svc, "", err
	}
	// Do not reveal that the service exists to consumers without a connection.
	connID, err := p.Store.FindActiveConnection(r.Context(), consumer.Kind, consumer.ID, svc.ID)
	if errors.Is(err, store.ErrNotFound) {
		return consumer, svc, "", httpx.ErrNotFound
	}
	if err != nil {
		return consumer, svc, "", err
	}
	// A private service does not exist for callers on the internet: same 404 as
	// a missing service, but the owner sees the refused call in the call log.
	if !svc.Public && FromInternet(r) {
		p.recordBlocked(r, consumer, svc, connID, string(want), http.StatusNotFound,
			"private service called from the internet")
		return consumer, svc, "", errPrivate
	}
	// An A2A agent that exports MCP also answers on the MCP route (the facade).
	if svc.Type != want && !(want == store.TypeMCP && svc.ExportsMCP()) {
		return consumer, svc, "", httpx.NewError(http.StatusNotFound, "wrong_protocol",
			"this service is of type "+string(svc.Type))
	}
	if !svc.Reachable() {
		return consumer, svc, "", httpx.NewError(http.StatusServiceUnavailable, "service_unavailable", "service is pending or disabled")
	}
	// Only healthy services receive calls.
	if !svc.Available() {
		reason := svc.HealthError
		if reason == "" {
			reason = "health check not passing"
		}
		p.recordBlocked(r, consumer, svc, connID, string(want), http.StatusServiceUnavailable,
			"service unavailable ("+reason+")")
		return consumer, svc, "", httpx.NewError(http.StatusServiceUnavailable, CodeUnavailableHealth,
			"service is unavailable: "+reason)
	}
	return consumer, svc, connID, nil
}

// Register adds the proxy routes to the mux.
func (p *Proxy) Register(mux *http.ServeMux) {
	mux.Handle("GET /s/{ns}/{alias}/.well-known/agent-card.json", p.handler(p.agentCard))
	mux.Handle("POST /s/{ns}/{alias}/a2a", p.handler(p.a2a))
	mux.Handle("/s/{ns}/{alias}/mcp", p.handler(p.mcp))
	mux.Handle("/s/{ns}/{alias}/rest/{path...}", p.handler(p.rest))
}

// handler counts the calls refused before reaching a service, by error code.
func (p *Proxy) handler(h httpx.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		err := h(w, r)
		if err != nil {
			reason := "internal"
			var e *httpx.Error
			if errors.As(err, &e) {
				reason = e.Code
			}
			if errors.Is(err, errPrivate) {
				reason = "service_private"
			}
			if reason == CodeUnavailableHealth && p.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int(p.RetryAfter.Seconds())))
			}
			p.Metrics.ProxyDenied(reason)
		}
		return err
	})
}

// ---------- A2A ----------

func (p *Proxy) storedCard(ctx context.Context, svc store.Service) (*a2a.AgentCard, error) {
	d, err := p.Store.GetCurrentDescriptor(ctx, svc.ID)
	if err != nil {
		return nil, err
	}
	var card a2a.AgentCard
	if err := json.Unmarshal(d.Body, &card); err != nil {
		return nil, err
	}
	return &card, nil
}

func (p *Proxy) agentCard(w http.ResponseWriter, r *http.Request) error {
	_, svc, _, err := p.target(r, store.TypeA2A)
	if err != nil {
		return err
	}
	card, err := p.storedCard(r.Context(), svc)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, VirtualCard(card, p.PublicURL, svc))
	return nil
}

// VirtualCard rewrites the card so the consumer only talks to the gateway.
func VirtualCard(orig *a2a.AgentCard, publicURL string, svc store.Service) *a2a.AgentCard {
	c := *orig
	c.SupportedInterfaces = []*a2a.AgentInterface{{
		URL:             publicURL + "/s/" + svc.Namespace + "/" + svc.Alias + "/a2a",
		ProtocolBinding: a2a.TransportProtocolJSONRPC,
		ProtocolVersion: a2a.Version,
	}}
	c.SecuritySchemes = a2a.NamedSecuritySchemes{
		"gatewayApiKey": a2a.APIKeySecurityScheme{
			Description: "API key issued by the gateway to the consumer",
			Location:    a2a.APIKeySecuritySchemeLocationHeader,
			Name:        APIKeyHeader,
		},
	}
	c.SecurityRequirements = a2a.SecurityRequirementsOptions{{"gatewayApiKey": {}}}
	c.Signatures = nil // the original signature is not valid for the rewritten card
	// Push notifications go through the gateway only in phase 2.
	c.Capabilities.PushNotifications = false
	return &c
}

func (p *Proxy) a2a(w http.ResponseWriter, r *http.Request) error {
	consumer, svc, connID, err := p.target(r, store.TypeA2A)
	if err != nil {
		return err
	}
	card, err := p.storedCard(r.Context(), svc)
	if err != nil {
		return err
	}
	iface, err := registry.JSONRPCInterface(card)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bad_card", err.Error())
	}
	up, err := url.Parse(iface.URL)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bad_card", "invalid interface URL")
	}
	method, taskID := peekJSONRPC(r)
	p.forward(w, r, consumer, svc, connID, up, "a2a", method, taskID)
	return nil
}

// ---------- MCP ----------

func (p *Proxy) mcp(w http.ResponseWriter, r *http.Request) error {
	consumer, svc, connID, err := p.target(r, store.TypeMCP)
	if err != nil {
		return err
	}
	if svc.Type == store.TypeA2A {
		return p.mcpBridge(w, r, consumer, svc, connID)
	}
	up, err := url.Parse(svc.BaseURL)
	if err != nil {
		return err
	}
	method := r.Header.Get("Mcp-Method") // 2026-07-28 sends the method in a header
	if method == "" {
		method, _ = peekJSONRPC(r)
	}
	if name := r.Header.Get("Mcp-Name"); name != "" {
		method += " " + name
	}
	// With a single upstream per service, 2025-11-25 sessions (Mcp-Session-Id)
	// always land on the same target; the header is passed through unchanged.
	p.forward(w, r, consumer, svc, connID, up, "mcp", method, "")
	return nil
}

// ---------- REST ----------

func (p *Proxy) rest(w http.ResponseWriter, r *http.Request) error {
	consumer, svc, connID, err := p.target(r, store.TypeREST)
	if err != nil {
		return err
	}
	base, err := url.Parse(svc.BaseURL)
	if err != nil {
		return err
	}
	rest := r.PathValue("path")
	up := *base
	up.Path = strings.TrimRight(base.Path, "/") + "/" + rest
	up.RawPath = ""
	p.forward(w, r, consumer, svc, connID, &up, "rest", r.Method+" /"+rest, "")
	return nil
}

// ---------- shared forwarding ----------

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, consumer store.Consumer, svc store.Service,
	connID string, upstream *url.URL, protocol, method, taskID string) {

	p.track(w, r, consumer, svc, connID, protocol, method, func(w http.ResponseWriter, r *http.Request) (string, error) {
		cred, credErr := p.Store.GetOutboundCredential(r.Context(), svc.ID)
		if credErr != nil && !errors.Is(credErr, store.ErrNotFound) {
			httpx.WriteError(w, credErr)
			return taskID, nil
		}
		var upstreamErr error
		rp := &httputil.ReverseProxy{
			Transport:     p.Transport,
			FlushInterval: -1, // forward SSE events immediately
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.Out.URL = &url.URL{
					Scheme: upstream.Scheme, Host: upstream.Host, Path: upstream.Path,
					RawQuery: joinQuery(upstream.RawQuery, pr.In.URL.RawQuery),
				}
				pr.Out.Host = upstream.Host
				// The consumer's credential never reaches the upstream.
				pr.Out.Header.Del("Authorization")
				pr.Out.Header.Del(APIKeyHeader)
				pr.Out.Header.Del("Cookie")
				pr.Out.Header.Set(CallerHeader, consumer.Ref())
				if credErr == nil {
					p.applyCredential(pr.Out, cred)
				}
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				upstreamErr = err
				httpx.JSON(w, http.StatusBadGateway, httpx.NewError(http.StatusBadGateway, "upstream_error", "failed to call the service"))
			},
		}
		rp.ServeHTTP(w, r)
		return taskID, upstreamErr
	})
}

// track runs serve, which answers the consumer, and records the call: metrics,
// live counters, the structured log line and the call log. serve returns the
// task id for the log and the error of the call to the service, if any.
func (p *Proxy) track(w http.ResponseWriter, r *http.Request, consumer store.Consumer, svc store.Service,
	connID, protocol, method string, serve func(http.ResponseWriter, *http.Request) (string, error)) {

	start := time.Now()
	svcRef := svc.Namespace + "/" + svc.Alias
	liveKeys := obs.Keys(svc.ID, connID)
	p.Metrics.ProxyStart(svcRef, protocol)
	p.Live.Start(liveKeys)
	info := obs.FromContext(r.Context())
	log := obs.Logger(r.Context(), p.Log)

	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	body := &countingReader{r: r.Body}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = body
	}
	taskID, upstreamErr := serve(rec, r)

	elapsed := time.Since(start)
	ttfb := elapsed
	if !rec.first.IsZero() {
		ttfb = rec.first.Sub(start)
	}
	entry := store.CallLog{
		ConsumerKind: consumer.Kind, ConsumerID: consumer.ID, TargetServiceID: svc.ID,
		Protocol: protocol, Method: method, TaskID: taskID, StatusCode: rec.status,
		LatencyMS: int(elapsed.Milliseconds()), TTFBMS: int(ttfb.Milliseconds()),
		BytesIn: body.n, BytesOut: rec.bytes, RequestID: info.RequestID, TraceID: info.TraceID,
	}
	if connID != "" {
		entry.ConnectionID = &connID
	}
	if upstreamErr != nil {
		entry.Error = upstreamErr.Error()
		log.Warn("upstream failed", "service", svcRef, "err", upstreamErr)
	}
	failed := upstreamErr != nil || rec.status >= 400
	p.Metrics.ProxyDone(obs.ProxyCall{
		Service: svcRef, Protocol: protocol, Consumer: consumer.Ref(), Status: rec.status,
		UpstreamFailed: upstreamErr != nil, Duration: elapsed, TTFB: ttfb, BytesIn: body.n, BytesOut: rec.bytes,
	})
	p.Live.Done(liveKeys, failed)
	log.Info("call", "service", svcRef, "consumer", consumer.Ref(), "protocol", protocol, "method", method,
		"status", rec.status, "latency_ms", entry.LatencyMS, "ttfb_ms", entry.TTFBMS,
		"bytes_in", body.n, "bytes_out", rec.bytes, "connection_id", connID)
	// Logging must not delay the response or die with the request.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := p.Store.InsertCall(ctx, entry); err != nil {
			p.Metrics.CallLogError()
			log.Error("writing call_log", "err", err)
		}
	}()
}

// recordBlocked writes a call refused before reaching the service (unavailable,
// or private and called from the internet) to the call log, so the panel shows
// it next to the calls that went through.
func (p *Proxy) recordBlocked(r *http.Request, consumer store.Consumer, svc store.Service, connID, protocol string,
	status int, reason string) {
	info := obs.FromContext(r.Context())
	method := ""
	switch protocol {
	case "rest":
		method = r.Method + " /" + r.PathValue("path")
	case "mcp":
		method = r.Header.Get("Mcp-Method")
	}
	if strings.HasSuffix(r.URL.Path, "/agent-card.json") {
		method = "GET agent-card"
	}
	entry := store.CallLog{
		ConsumerKind: consumer.Kind, ConsumerID: consumer.ID, TargetServiceID: svc.ID, Protocol: protocol,
		Method: method, StatusCode: status, RequestID: info.RequestID, TraceID: info.TraceID,
		Error: "blocked: " + reason,
	}
	if connID != "" {
		entry.ConnectionID = &connID
	}
	keys := obs.Keys(svc.ID, connID)
	p.Live.Start(keys)
	p.Live.Done(keys, true)
	obs.Logger(r.Context(), p.Log).Info("call blocked", "service", svc.Namespace+"/"+svc.Alias,
		"consumer", consumer.Ref(), "reason", reason)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := p.Store.InsertCall(ctx, entry); err != nil {
			p.Metrics.CallLogError()
			p.Log.Error("writing call_log", "err", err)
		}
	}()
}

// countingReader counts the request bytes sent to the service.
type countingReader struct {
	r io.ReadCloser
	n int64
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

func (c *countingReader) Close() error { return c.r.Close() }

func (p *Proxy) applyCredential(out *http.Request, cred store.Credential) {
	secret, err := p.Sealer.Open(cred.SecretEnc)
	if err != nil {
		p.Log.Error("opening outbound credential", "credential", cred.ID, "err", err)
		return
	}
	switch cred.Kind {
	case store.CredOutboundBearer:
		out.Header.Set("Authorization", "Bearer "+secret)
	case store.CredOutboundHeader:
		if cred.HeaderName != nil {
			out.Header.Set(*cred.HeaderName, secret)
		}
	}
}

func joinQuery(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "&" + b
}

// peekJSONRPC reads the method and any task id without consuming the body.
func peekJSONRPC(r *http.Request) (method, taskID string) {
	if r.Body == nil {
		return "", ""
	}
	const limit = 1 << 20
	buf, err := io.ReadAll(io.LimitReader(r.Body, limit))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), r.Body))
	if err != nil {
		return "", ""
	}
	var msg struct {
		Method string `json:"method"`
		Params struct {
			ID      string `json:"id"`
			TaskID  string `json:"taskId"`
			Message struct {
				TaskID string `json:"taskId"`
			} `json:"message"`
		} `json:"params"`
	}
	if json.Unmarshal(buf, &msg) != nil {
		return "", ""
	}
	taskID = firstNonEmpty(msg.Params.TaskID, msg.Params.Message.TaskID)
	if taskID == "" && strings.Contains(msg.Method, "Task") {
		taskID = msg.Params.ID
	}
	return msg.Method, taskID
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
	first  time.Time // when the response started (time to first byte)
	bytes  int64
}

func (s *statusRecorder) mark() {
	if s.first.IsZero() {
		s.first = time.Now()
	}
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wrote {
		s.status, s.wrote = code, true
		s.mark()
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wrote = true
	s.mark()
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// Flush and Unwrap keep SSE streaming working through the recorder.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
