// Package proxy encaminha chamadas de consumidores (agentes e clientes externos)
// para os serviços registrados, conferindo a conexão a cada requisição.
//
// Rotas atendidas, todas sob /s/{ns}/{alias}/:
//
//	GET  .well-known/agent-card.json  card virtual do agente (tipo a2a)
//	POST a2a                          JSON-RPC A2A v1.0, inclusive streaming SSE
//	*    mcp                          MCP Streamable HTTP (2026-07-28 e 2025-11-25)
//	*    rest/{path...}               reverse proxy para a API REST
//
// O proxy é transparente: não desserializa o tráfego, só lê o método JSON-RPC
// para o log. Isso mantém o streaming SSE e as sessões MCP intactos.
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
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// CallerHeader leva ao destino o ns/alias de quem chamou.
const CallerHeader = "X-Gateway-Caller"

// APIKeyHeader é onde o consumidor pode mandar a key (alternativa ao Bearer).
const APIKeyHeader = "X-API-Key"

// Store é o subconjunto do banco que o proxy usa.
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
}

// Authenticate resolve o consumidor a partir da API key.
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
		return c, httpx.NewError(http.StatusForbidden, "consumer_inactive", "consumidor pendente ou desativado")
	}
	return c, nil
}

// target resolve o serviço do path e confere a conexão.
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
	// Não revela que o serviço existe para quem não tem conexão.
	connID, err := p.Store.FindActiveConnection(r.Context(), consumer.Kind, consumer.ID, svc.ID)
	if errors.Is(err, store.ErrNotFound) {
		return consumer, svc, "", httpx.ErrNotFound
	}
	if err != nil {
		return consumer, svc, "", err
	}
	if svc.Type != want {
		return consumer, svc, "", httpx.NewError(http.StatusNotFound, "wrong_protocol",
			"este serviço é do tipo "+string(svc.Type))
	}
	if !svc.Reachable() {
		return consumer, svc, "", httpx.NewError(http.StatusServiceUnavailable, "service_unavailable", "serviço pendente ou desativado")
	}
	return consumer, svc, connID, nil
}

// Register adiciona as rotas do proxy ao mux.
func (p *Proxy) Register(mux *http.ServeMux) {
	mux.Handle("GET /s/{ns}/{alias}/.well-known/agent-card.json", httpx.Handler(p.agentCard))
	mux.Handle("POST /s/{ns}/{alias}/a2a", httpx.Handler(p.a2a))
	mux.Handle("/s/{ns}/{alias}/mcp", httpx.Handler(p.mcp))
	mux.Handle("/s/{ns}/{alias}/rest/{path...}", httpx.Handler(p.rest))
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

// VirtualCard reescreve o card para que o consumidor fale só com o gateway.
func VirtualCard(orig *a2a.AgentCard, publicURL string, svc store.Service) *a2a.AgentCard {
	c := *orig
	c.SupportedInterfaces = []*a2a.AgentInterface{{
		URL:             publicURL + "/s/" + svc.Namespace + "/" + svc.Alias + "/a2a",
		ProtocolBinding: a2a.TransportProtocolJSONRPC,
		ProtocolVersion: a2a.Version,
	}}
	c.SecuritySchemes = a2a.NamedSecuritySchemes{
		"gatewayApiKey": a2a.APIKeySecurityScheme{
			Description: "API key emitida pelo gateway para o consumidor",
			Location:    a2a.APIKeySecuritySchemeLocationHeader,
			Name:        APIKeyHeader,
		},
	}
	c.SecurityRequirements = a2a.SecurityRequirementsOptions{{"gatewayApiKey": {}}}
	c.Signatures = nil // a assinatura original não vale para o card reescrito
	// Push notifications passam pelo gateway só na fase 2.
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
		return httpx.NewError(http.StatusBadGateway, "bad_card", "URL da interface inválida")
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
	up, err := url.Parse(svc.BaseURL)
	if err != nil {
		return err
	}
	method := r.Header.Get("Mcp-Method") // 2026-07-28 manda o método no header
	if method == "" {
		method, _ = peekJSONRPC(r)
	}
	if name := r.Header.Get("Mcp-Name"); name != "" {
		method += " " + name
	}
	// Com um único upstream por serviço, as sessões da 2025-11-25 (Mcp-Session-Id)
	// sempre caem no mesmo destino; o header passa adiante sem mudança.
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

// ---------- encaminhamento comum ----------

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, consumer store.Consumer, svc store.Service,
	connID string, upstream *url.URL, protocol, method, taskID string) {

	start := time.Now()
	cred, credErr := p.Store.GetOutboundCredential(r.Context(), svc.ID)
	if credErr != nil && !errors.Is(credErr, store.ErrNotFound) {
		httpx.WriteError(w, credErr)
		return
	}
	var upstreamErr error
	rp := &httputil.ReverseProxy{
		Transport:     p.Transport,
		FlushInterval: -1, // repassa eventos SSE imediatamente
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL = &url.URL{
				Scheme: upstream.Scheme, Host: upstream.Host, Path: upstream.Path,
				RawQuery: joinQuery(upstream.RawQuery, pr.In.URL.RawQuery),
			}
			pr.Out.Host = upstream.Host
			// A credencial do consumidor nunca chega ao destino.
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
			httpx.JSON(w, http.StatusBadGateway, httpx.NewError(http.StatusBadGateway, "upstream_error", "falha ao chamar o serviço"))
		},
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	rp.ServeHTTP(rec, r)

	entry := store.CallLog{
		ConsumerKind: consumer.Kind, ConsumerID: consumer.ID, TargetServiceID: svc.ID,
		Protocol: protocol, Method: method, TaskID: taskID, StatusCode: rec.status,
		LatencyMS: int(time.Since(start).Milliseconds()),
	}
	if connID != "" {
		entry.ConnectionID = &connID
	}
	if upstreamErr != nil {
		entry.Error = upstreamErr.Error()
		p.Log.Warn("upstream falhou", "service", svc.Namespace+"/"+svc.Alias, "err", upstreamErr)
	}
	// O log não deve atrasar a resposta nem morrer junto com a requisição.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := p.Store.InsertCall(ctx, entry); err != nil {
			p.Log.Error("gravando call_log", "err", err)
		}
	}()
}

func (p *Proxy) applyCredential(out *http.Request, cred store.Credential) {
	secret, err := p.Sealer.Open(cred.SecretEnc)
	if err != nil {
		p.Log.Error("abrindo credencial de saída", "credential", cred.ID, "err", err)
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

// peekJSONRPC lê o método e um eventual id de task sem consumir o corpo.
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
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wrote {
		s.status, s.wrote = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(b)
}

// Flush e Unwrap mantêm o streaming SSE funcionando através do recorder.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
