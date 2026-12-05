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

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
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
	path, caller, authz, apiKey, query string
}

func setup(t *testing.T) (*httptest.Server, *fakeStore, string, chan seen) {
	t.Helper()
	got := make(chan seen, 10)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.URL.Path, r.Header.Get(CallerHeader), r.Header.Get("Authorization"), r.Header.Get(APIKeyHeader), r.URL.RawQuery}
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
		Name: "Faturamento", Description: "agente de teste",
		SupportedInterfaces: []*a2a.AgentInterface{a2a.NewAgentInterface(upstream.URL+"/invoke", a2a.TransportProtocolJSONRPC)},
		Capabilities:        a2a.AgentCapabilities{Streaming: true, PushNotifications: true},
	}
	cardJSON, _ := json.Marshal(card)
	fs := &fakeStore{
		keyHash: hash, keyPrefix: prefix,
		consumer: store.Consumer{Kind: store.KindService, ID: "caller-id", Namespace: "andre", Alias: "vendas"},
		services: map[string]store.Service{
			"andre/faturamento": {ID: "svc-a2a", Namespace: "andre", Alias: "faturamento", Type: store.TypeA2A, Status: store.StatusActive},
			"andre/crm":         {ID: "svc-rest", Namespace: "andre", Alias: "crm", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL + "/api"},
			"andre/fechado":     {ID: "svc-closed", Namespace: "andre", Alias: "fechado", Type: store.TypeREST, Status: store.StatusActive, BaseURL: upstream.URL},
		},
		desc:  map[string]store.Descriptor{"svc-a2a": {Body: cardJSON}},
		conns: map[string]string{"caller-id|svc-a2a": "conn-1", "caller-id|svc-rest": "conn-2"},
		outbound: map[string]store.Credential{
			"svc-rest": {Kind: store.CredOutboundBearer, SecretEnc: sealer.Seal("segredo-do-crm")},
		},
	}
	p := &Proxy{Store: fs, Sealer: sealer, Transport: http.DefaultTransport, PublicURL: "https://gw.example", Log: slog.New(slog.DiscardHandler)}
	mux := http.NewServeMux()
	p.Register(mux)
	gw := httptest.NewServer(mux)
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
	resp := do(t, "POST", gw.URL+"/s/andre/faturamento/a2a", key,
		`{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"taskId":"t-9"}}}`)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	s := <-got
	if s.path != "/invoke" {
		t.Errorf("path = %q, esperado /invoke", s.path)
	}
	if s.caller != "andre/vendas" {
		t.Errorf("caller = %q", s.caller)
	}
	if s.authz != "" || s.apiKey != "" {
		t.Errorf("credencial do consumidor vazou para o destino: %q %q", s.authz, s.apiKey)
	}
	waitCalls(t, fs, 1)
	c := fs.calls[0]
	if c.Method != "SendMessage" || c.TaskID != "t-9" || c.Protocol != "a2a" || *c.ConnectionID != "conn-1" {
		t.Errorf("log inesperado: %+v", c)
	}
}

func TestCallerHeaderCannotBeSpoofed(t *testing.T) {
	gw, _, key, got := setup(t)
	req, _ := http.NewRequest("POST", gw.URL+"/s/andre/faturamento/a2a", strings.NewReader(`{}`))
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
	if r := do(t, "POST", gw.URL+"/s/andre/faturamento/a2a", "", `{}`); r.StatusCode != 401 {
		t.Errorf("sem key: %d", r.StatusCode)
	}
	if r := do(t, "POST", gw.URL+"/s/andre/faturamento/a2a", "agw_xxxxx_invalida", `{}`); r.StatusCode != 401 {
		t.Errorf("key inválida: %d", r.StatusCode)
	}
}

func TestNoConnectionLooksLikeNotFound(t *testing.T) {
	gw, _, key, _ := setup(t)
	if r := do(t, "GET", gw.URL+"/s/andre/fechado/rest/x", key, ""); r.StatusCode != 404 {
		t.Errorf("sem conexão: %d", r.StatusCode)
	}
	if r := do(t, "GET", gw.URL+"/s/andre/naoexiste/rest/x", key, ""); r.StatusCode != 404 {
		t.Errorf("inexistente: %d", r.StatusCode)
	}
}

func TestWrongProtocol(t *testing.T) {
	gw, _, key, _ := setup(t)
	if r := do(t, "POST", gw.URL+"/s/andre/crm/mcp", key, `{}`); r.StatusCode != 404 {
		t.Errorf("tipo errado: %d", r.StatusCode)
	}
}

func TestRESTForwardWithOutboundCredential(t *testing.T) {
	gw, fs, key, got := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/crm/rest/clientes/42?ativo=true", key, "")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	s := <-got
	if s.path != "/api/clientes/42" || s.query != "ativo=true" {
		t.Errorf("destino = %q ? %q", s.path, s.query)
	}
	if s.authz != "Bearer segredo-do-crm" {
		t.Errorf("credencial de saída = %q", s.authz)
	}
	waitCalls(t, fs, 1)
	if fs.calls[0].Method != "GET /clientes/42" {
		t.Errorf("método no log = %q", fs.calls[0].Method)
	}
}

func TestSSEStreamsThrough(t *testing.T) {
	gw, _, key, _ := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/crm/rest/stream", key, "")
	body, _ := io.ReadAll(resp.Body)
	if strings.Count(string(body), "data: evento") != 3 {
		t.Errorf("stream incompleto: %q", body)
	}
}

func TestVirtualCard(t *testing.T) {
	gw, _, key, _ := setup(t)
	resp := do(t, "GET", gw.URL+"/s/andre/faturamento/.well-known/agent-card.json", key, "")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var card a2a.AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil {
		t.Fatal(err)
	}
	if len(card.SupportedInterfaces) != 1 || card.SupportedInterfaces[0].URL != "https://gw.example/s/andre/faturamento/a2a" {
		t.Errorf("interfaces = %+v", card.SupportedInterfaces)
	}
	if card.Capabilities.PushNotifications {
		t.Error("push notifications deveriam vir desligadas no MVP")
	}
	if _, ok := card.SecuritySchemes["gatewayApiKey"]; !ok {
		t.Error("faltou o security scheme do gateway")
	}
	if card.Name != "Faturamento" {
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
	t.Fatalf("esperava %d chamadas no log", n)
}
