package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

type fakeStore struct {
	mu        sync.Mutex
	keyHash   string
	keyPrefix string
	consumer  store.Consumer
	services  map[string]store.Service // "ns/alias"
	desc      map[string]store.Descriptor
	conns     map[string]string // consumerID|targetID -> connID
	outbound  map[string]store.Credential
	calls     []store.CallLog
	proxy     *Proxy
}

func (f *fakeStore) GetInboundKeyByPrefix(_ context.Context, prefix string) (store.Credential, error) {
	if prefix != f.keyPrefix {
		return store.Credential{}, store.ErrNotFound
	}
	h := f.keyHash
	return store.Credential{OwnerKind: f.consumer.Kind, OwnerID: f.consumer.ID, SecretHash: &h}, nil
}
func (f *fakeStore) ResolveConsumer(context.Context, string, string) (store.Consumer, string, error) {
	return f.consumer, store.StatusActive, nil
}
func (f *fakeStore) GetServiceByName(_ context.Context, ns, alias string) (store.Service, error) {
	s, ok := f.services[ns+"/"+alias]
	if !ok {
		return s, store.ErrNotFound
	}
	return s, nil
}
func (f *fakeStore) FindActiveConnection(_ context.Context, _ string, consumerID, targetID string) (string, error) {
	id, ok := f.conns[consumerID+"|"+targetID]
	if !ok {
		return "", store.ErrNotFound
	}
	return id, nil
}
func (f *fakeStore) GetCurrentDescriptor(_ context.Context, id string) (store.Descriptor, error) {
	d, ok := f.desc[id]
	if !ok {
		return d, store.ErrNotFound
	}
	return d, nil
}
func (f *fakeStore) GetOutboundCredential(_ context.Context, id string) (store.Credential, error) {
	c, ok := f.outbound[id]
	if !ok {
		return c, store.ErrNotFound
	}
	return c, nil
}
func (f *fakeStore) InsertCall(_ context.Context, c store.CallLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	return nil
}

type seen struct {
	path, caller, authz, apiKey, query, requestID, traceparent string
}

func setup(t *testing.T) (*httptest.Server, *fakeStore, string, chan seen) {
	t.Helper()
	got := make(chan seen, 10)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.URL.Path, r.Header.Get(CallerHeader), r.Header.Get("Authorization"), r.Header.Get(APIKeyHeader),
			r.URL.RawQuery, r.Header.Get(obs.RequestIDHeader), r.Header.Get(obs.TraceparentHeader)}
		if strings.HasSuffix(r.URL.Path, "/stream") {
			w.Header().Set("Content-Type", "text/event-stream")
			for i := 0; i < 3; i++ {
				_, _ = io.WriteString(w, "data: evento\n\n")
				w.(http.Flusher).Flush()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	t.Cleanup(upstream.Close)

	key, prefix, hash := auth.NewAPIKey()
	sealer := auth.NewSealer([32]byte{1})
	card := a2a.AgentCard{
		Name: "Billing", Description: "test agent",
		SupportedInterfaces: []*a2a.AgentInterface{a2a.NewAgentInterface(upstream.URL+"/invoke", a2a.TransportProtocolJSONRPC)},
		Capabilities:        a2a.AgentCapabilities{Streaming: true, PushNotifications: true},
	}
	cardJSON, _ := json.Marshal(card)
	fs := &fakeStore{
		keyHash: hash, keyPrefix: prefix,
		consumer: store.Consumer{Kind: store.KindService, ID: "caller-id", Namespace: "andre", Alias: "vendas"},
		services: map[string]store.Service{
			"andre/billing": {ID: "svc-a2a", Namespace: "andre", Alias: "billing", Type: store.TypeA2A, Status: store.StatusActive, HealthStatus: store.HealthAvailable, Public: true},
			"andre/crm":     {ID: "svc-rest", Namespace: "andre", Alias: "crm", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL + "/api", HealthStatus: store.HealthAvailable, Public: true},
			"andre/interno": {ID: "svc-private", Namespace: "andre", Alias: "interno", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL, HealthStatus: store.HealthAvailable},
			"andre/fechado": {ID: "svc-closed", Namespace: "andre", Alias: "fechado", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL, HealthStatus: store.HealthAvailable},
			"andre/doente":  {ID: "svc-sick", Namespace: "andre", Alias: "doente", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL, HealthStatus: store.HealthUnavailable, HealthError: "no health route configured"},
		},
		desc:  map[string]store.Descriptor{"svc-a2a": {Body: cardJSON}},
		conns: map[string]string{"caller-id|svc-a2a": "conn-1", "caller-id|svc-rest": "conn-2", "caller-id|svc-sick": "conn-3", "caller-id|svc-private": "conn-4"},
		outbound: map[string]store.Credential{
			"svc-rest": {Kind: store.CredOutboundBearer, SecretEnc: sealer.Seal("segredo-do-crm")},
		},
	}
	log := slog.New(slog.DiscardHandler)
	metrics := obs.NewMetrics()
	p := &Proxy{Store: fs, Sealer: sealer, Transport: http.DefaultTransport, PublicURL: "https://gw.example", Log: log,
		Metrics: metrics, Live: obs.NewLive(), RetryAfter: 30 * time.Second}
	fs.proxy = p
	mux := http.NewServeMux()
	p.Register(mux)
	gw := httptest.NewServer(obs.Middleware(log, metrics, mux))
	t.Cleanup(gw.Close)
	return gw, fs, key, got
}

func do(t *testing.T, method, url, key, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestA2AForwardRewritesIdentity(t *testing.T) {
	gw, fs, key, got := setup(t)
	resp := do(t, "POST", gw.URL+"/s/andre/billing/a2a", key,
		`{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"taskId":"t-9"}}}`)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	s := <-got
	if s.path != "/invoke" {
		t.Errorf("path = %q, want /invoke", s.path)
	}
	if s.caller != "andre/vendas" {
		t.Errorf("caller = %q", s.caller)
	}
	if s.authz != "" || s.apiKey != "" {
		t.Errorf("consumer credential leaked to the upstream: %q %q", s.authz, s.apiKey)
	}
	waitCalls(t, fs, 1)
	c := fs.calls[0]
	if c.Method != "SendMessage" || c.TaskID != "t-9" || c.Protocol != "a2a" || *c.ConnectionID != "conn-1" {
		t.Errorf("unexpected log: %+v", c)
	}
}

func TestCallerHeaderCannotBeSpoofed(t *testing.T) {
	gw, _, key, got := setup(t)
	req, _ := http.NewRequest("POST", gw.URL+"/s/andre/billing/a2a", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(CallerHeader, "outro/agente")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if s := <-got; s.caller != "andre/vendas" {
		t.Errorf("caller = %q", s.caller)
	}
}

func TestRequiresValidKey(t *testing.T) {
	gw, _, _, _ := setup(t)
	if r := do(t, "POST", gw.URL+"/s/andre/billing/a2a", "", `{}`); r.StatusCode != 401 {
		t.Errorf("no key: %d", r.StatusCode)
	}
	if r := do(t, "POST", gw.URL+"/s/andre/billing/a2a", "agw_xxxxx_invalid", `{}`); r.StatusCode != 401 {
		t.Errorf("invalid key: %d", r.StatusCode)
	}
}

func TestNoConnectionLooksLikeNotFound(t *testing.T) {
	gw, _, key, _ := setup(t)
	if r := do(t, "GET", gw.URL+"/s/andre/fechado/rest/x", key, ""); r.StatusCode != 404 {
		t.Errorf("no connection: %d", r.StatusCode)
	}
	if r := do(t, "GET", gw.URL+"/s/andre/naoexiste/rest/x", key, ""); r.StatusCode != 404 {
		t.Errorf("nonexistent: %d", r.StatusCode)
	}
}

func TestWrongProtocol(t *testing.T) {
	gw, _, key, _ := setup(t)
	if r := do(t, "POST", gw.URL+"/s/andre/crm/mcp", key, `{}`); r.StatusCode != 404 {
		t.Errorf("wrong type: %d", r.StatusCode)
	}
}

func TestRESTForwardWithOutboundCredential(t *testing.T) {
	gw, fs, key, got := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/crm/rest/customers/42?active=true", key, "")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	s := <-got
	if s.path != "/api/customers/42" || s.query != "active=true" {
		t.Errorf("upstream = %q ? %q", s.path, s.query)
	}
	if s.authz != "Bearer segredo-do-crm" {
		t.Errorf("outbound credential = %q", s.authz)
	}
	waitCalls(t, fs, 1)
	if fs.calls[0].Method != "GET /customers/42" {
		t.Errorf("logged method = %q", fs.calls[0].Method)
	}
}

func TestSSEStreamsThrough(t *testing.T) {
	gw, _, key, _ := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/crm/rest/stream", key, "")
	body, _ := io.ReadAll(resp.Body)
	if strings.Count(string(body), "data: evento") != 3 {
		t.Errorf("incomplete stream: %q", body)
	}
}

func TestVirtualCard(t *testing.T) {
	gw, _, key, _ := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/billing/.well-known/agent-card.json", key, "")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var card a2a.AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil {
		t.Fatal(err)
	}
	if len(card.SupportedInterfaces) != 1 || card.SupportedInterfaces[0].URL != "https://gw.example/s/andre/billing/a2a" {
		t.Errorf("interfaces = %+v", card.SupportedInterfaces)
	}
	if card.Capabilities.PushNotifications {
		t.Error("push notifications should be off in the MVP")
	}
	if _, ok := card.SecuritySchemes["gatewayApiKey"]; !ok {
		t.Error("missing the gateway security scheme")
	}
	if card.Name != "Billing" {
		t.Errorf("name = %q", card.Name)
	}
}

func waitCalls(t *testing.T, fs *fakeStore, n int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		fs.mu.Lock()
		ok := len(fs.calls) >= n
		fs.mu.Unlock()
		if ok {
			return
		}
		<-timeAfter()
	}
	t.Fatalf("expected %d calls in the log", n)
}

func TestObservabilityFields(t *testing.T) {
	gw, fs, key, got := setup(t)
	req, _ := http.NewRequest("POST", gw.URL+"/s/andre/crm/rest/orders", strings.NewReader(`{"item":42}`))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(obs.RequestIDHeader, "req-abc")
	req.Header.Set(obs.TraceparentHeader, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get(obs.TraceIDHeader) != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("X-Trace-Id = %q", resp.Header.Get(obs.TraceIDHeader))
	}
	s := <-got
	if s.requestID != "req-abc" || !strings.HasPrefix(s.traceparent, "00-4bf92f3577b34da6a3ce929d0e0e4736-") {
		t.Errorf("upstream ids: %q %q", s.requestID, s.traceparent)
	}
	waitCalls(t, fs, 1)
	c := fs.calls[0]
	if c.RequestID != "req-abc" || c.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" ||
		c.BytesIn != int64(len(`{"item":42}`)) || c.BytesOut != int64(len(body)) || c.TTFBMS > c.LatencyMS {
		t.Errorf("call log: %+v", c)
	}
	live := fs.proxy.Live.Snapshot()
	// The call finished in the current second, which the live window only counts once it is over.
	if svc := live["service:svc-rest"]; svc.Inflight != 0 {
		t.Errorf("service still in flight: %+v", svc)
	}
}

func TestDeniedCallsAreCounted(t *testing.T) {
	gw, fs, key, _ := setup(t)
	do(t, "POST", gw.URL+"/s/andre/billing/a2a", "", `{}`)
	do(t, "GET", gw.URL+"/s/andre/fechado/rest/x", key, "")
	srv := httptest.NewServer(fs.proxy.Metrics.Handler())
	defer srv.Close()
	resp := do(t, "GET", srv.URL, "", "")
	b, _ := io.ReadAll(resp.Body)
	for _, want := range []string{`gateway_proxy_denied_total{reason="unauthorized"} 1`, `gateway_proxy_denied_total{reason="not_found"} 1`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestUnavailableServiceIsBlocked(t *testing.T) {
	gw, fs, key, got := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/doente/rest/x", key, "")
	if resp.StatusCode != 503 || resp.Header.Get("Retry-After") != "30" {
		t.Fatalf("status %d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	var e struct{ Code string }
	_ = json.NewDecoder(resp.Body).Decode(&e)
	if e.Code != CodeUnavailableHealth {
		t.Errorf("code = %q", e.Code)
	}
	select {
	case s := <-got:
		t.Fatalf("the call reached the service: %+v", s)
	default:
	}
	waitCalls(t, fs, 1)
	c := fs.calls[0]
	if c.StatusCode != 503 || !strings.Contains(c.Error, "no health route") || c.Method != "GET /x" || *c.ConnectionID != "conn-3" {
		t.Errorf("logged: %+v", c)
	}
}

func TestPrivateServiceIsHiddenFromTheInternet(t *testing.T) {
	gw, fs, key, got := setup(t)
	// Through the panel's edge: same 404 as a missing service, and the call never leaves the gateway.
	req, _ := http.NewRequest("GET", gw.URL+"/s/andre/interno/rest/x", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(EdgeHeader, "public")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	missing := do(t, "GET", gw.URL+"/s/andre/naoexiste/rest/x", key, "")
	want, _ := io.ReadAll(missing.Body)
	if resp.StatusCode != 404 || string(body) != string(want) {
		t.Fatalf("private from the internet: %d %q, want 404 %q", resp.StatusCode, body, want)
	}
	select {
	case s := <-got:
		t.Fatalf("the call reached the service: %+v", s)
	default:
	}
	waitCalls(t, fs, 1)
	if c := fs.calls[0]; c.StatusCode != 404 || !strings.Contains(c.Error, "private") || *c.ConnectionID != "conn-4" {
		t.Errorf("logged: %+v", c)
	}
	// A public service still answers through the edge.
	req, _ = http.NewRequest("GET", gw.URL+"/s/andre/crm/rest/x", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(EdgeHeader, "public")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 200 {
		t.Fatalf("public through the edge: %v %v", resp, err)
	} else {
		resp.Body.Close()
	}
	<-got
	// On the private network (loopback here) the private service answers.
	if r := do(t, "GET", gw.URL+"/s/andre/interno/rest/x", key, ""); r.StatusCode != 200 {
		t.Errorf("private on the private network: %d", r.StatusCode)
	}
}

func TestFromInternet(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		header string
		want   bool
	}{
		{"railway private network", "[fd12:3456::1]:5000", "", false},
		{"docker network", "172.18.0.5:5000", "", false},
		{"loopback", "127.0.0.1:5000", "", false},
		{"public address", "203.0.113.9:5000", "", true},
		{"through the panel edge", "172.18.0.5:5000", EdgeHeader, true},
		{"through another proxy", "10.0.0.2:5000", "X-Forwarded-For", true},
		{"garbage address", "nope", "", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/s/a/b/a2a", nil)
		r.RemoteAddr = c.remote
		if c.header != "" {
			r.Header.Set(c.header, "1.2.3.4")
		}
		if got := FromInternet(r); got != c.want {
			t.Errorf("%s: FromInternet = %v, want %v", c.name, got, c.want)
		}
	}
}
