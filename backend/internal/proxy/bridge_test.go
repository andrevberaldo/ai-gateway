package proxy

import (
	"context"
	"encoding/json"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// bridgeSetup runs a real A2A agent (a2a-go) behind the gateway. andre/echo
// exports MCP; andre/plain does not.
func bridgeSetup(t *testing.T) (gw *httptest.Server, fs *fakeStore, key string, upstreamAuth chan string) {
	t.Helper()
	upstreamAuth = make(chan string, 10)
	executor := a2asrv.AgentExecutorFunc(func(_ context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			caller := ""
			if v, ok := ec.ServiceParams.Get(CallerHeader); ok && len(v) > 0 {
				caller = v[0]
			}
			text := ""
			if ec.Message != nil {
				for _, p := range ec.Message.Parts {
					text += p.Text()
				}
			}
			reply := a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart("echo for "+caller+": "+text))
			reply.ContextID = "ctx-1"
			yield(reply, nil)
		}
	})
	a2aHandler := a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamAuth <- r.Header.Get("Authorization")
		a2aHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(upstream.Close)

	card := a2a.AgentCard{
		Name: "Echo Agent", Description: "Repeats what it gets.", Version: "1.2.3",
		SupportedInterfaces: []*a2a.AgentInterface{a2a.NewAgentInterface(upstream.URL+"/invoke", a2a.TransportProtocolJSONRPC)},
		Skills:              []a2a.AgentSkill{{ID: "echo", Name: "Echo", Description: "Repeats the text", Examples: []string{"hello"}}},
	}
	cardJSON, _ := json.Marshal(card)
	key, prefix, hash := auth.NewAPIKey()
	sealer := auth.NewSealer([32]byte{2})
	fs = &fakeStore{
		keyHash: hash, keyPrefix: prefix,
		consumer: store.Consumer{Kind: store.KindClient, ID: "claude-id", Namespace: "andre", Alias: "claude"},
		services: map[string]store.Service{
			"andre/echo":  {ID: "svc-echo", Namespace: "andre", Alias: "echo", Type: store.TypeA2A, Status: store.StatusActive, HealthStatus: store.HealthAvailable, MCPExport: true},
			"andre/plain": {ID: "svc-plain", Namespace: "andre", Alias: "plain", Type: store.TypeA2A, Status: store.StatusActive, HealthStatus: store.HealthAvailable},
			"andre/sick":  {ID: "svc-sick", Namespace: "andre", Alias: "sick", Type: store.TypeA2A, Status: store.StatusActive, HealthStatus: store.HealthUnavailable, MCPExport: true},
		},
		desc:     map[string]store.Descriptor{"svc-echo": {Body: cardJSON}, "svc-plain": {Body: cardJSON}, "svc-sick": {Body: cardJSON}},
		conns:    map[string]string{"claude-id|svc-echo": "conn-e", "claude-id|svc-plain": "conn-p", "claude-id|svc-sick": "conn-s"},
		outbound: map[string]store.Credential{"svc-echo": {Kind: store.CredOutboundBearer, SecretEnc: sealer.Seal("agent-secret")}},
	}
	log := slog.New(slog.DiscardHandler)
	metrics := obs.NewMetrics()
	p := &Proxy{Store: fs, Sealer: sealer, Transport: http.DefaultTransport, PublicURL: "https://gw.example", Log: log,
		Metrics: metrics, Live: obs.NewLive()}
	fs.proxy = p
	mux := http.NewServeMux()
	p.Register(mux)
	gw = httptest.NewServer(obs.Middleware(log, metrics, mux))
	t.Cleanup(gw.Close)
	return gw, fs, key, upstreamAuth
}

func mcpSession(t *testing.T, url, key string) *mcp.ClientSession {
	t.Helper()
	httpc := &http.Client{Transport: keyTransport{key}}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	s, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: url, HTTPClient: httpc, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

type keyTransport struct{ key string }

func (k keyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+k.key)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPBridgeListsToolsFromCard(t *testing.T) {
	gw, _, key, _ := bridgeSetup(t)
	s := mcpSession(t, gw.URL+"/s/andre/echo/mcp", key)
	if got := s.InitializeResult().ServerInfo; got.Name != "andre/echo" || got.Title != "Echo Agent" || got.Version != "1.2.3" {
		t.Errorf("server info = %+v", got)
	}
	tools, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]*mcp.Tool{}
	for _, tl := range tools.Tools {
		names[tl.Name] = tl
	}
	send := names[ToolSendMessage]
	if send == nil || names[ToolGetTask] == nil {
		t.Fatalf("tools = %v", names)
	}
	for _, want := range []string{"Echo Agent", "Repeats what it gets.", "Echo: Repeats the text", `"hello"`} {
		if !strings.Contains(send.Description, want) {
			t.Errorf("send_message description lacks %q: %s", want, send.Description)
		}
	}
}

func TestMCPBridgeSendMessage(t *testing.T) {
	gw, fs, key, upstreamAuth := bridgeSetup(t)
	s := mcpSession(t, gw.URL+"/s/andre/echo/mcp", key)
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolSendMessage, Arguments: map[string]any{"message": "oi"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content[0])
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "echo for andre/claude: oi") || !strings.Contains(text, "context_id: ctx-1") {
		t.Errorf("text = %q", text)
	}
	var out AgentReply
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &out)
	if out.Kind != "message" || out.ContextID != "ctx-1" {
		t.Errorf("structured = %+v", out)
	}
	// The agent gets the gateway's outbound credential, never the consumer's key.
	if a := <-upstreamAuth; a != "Bearer agent-secret" {
		t.Errorf("upstream Authorization = %q", a)
	}
	// Every MCP request is in the call log, the tool call with its name.
	c := waitCall(t, fs, "tools/call send_message")
	if c.Protocol != "mcp" || *c.ConnectionID != "conn-e" || c.StatusCode != 200 || c.Error != "" {
		t.Errorf("call log = %+v", c)
	}
}

func TestMCPBridgeKeepsA2ARoute(t *testing.T) {
	gw, _, key, _ := bridgeSetup(t)
	req, _ := http.NewRequest("POST", gw.URL+"/s/andre/echo/a2a", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"a2a"}]}}}`))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("a2a route: %d", resp.StatusCode)
	}
	var body struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(string(body.Result), "echo for andre/claude: a2a") {
		t.Errorf("a2a reply = %s %s", body.Result, body.Error)
	}
	if r := do(t, "GET", gw.URL+"/s/andre/echo/.well-known/agent-card.json", key, ""); r.StatusCode != 200 {
		t.Errorf("agent card: %d", r.StatusCode)
	}
}

func TestMCPBridgeOnlyWhenExported(t *testing.T) {
	gw, _, key, _ := bridgeSetup(t)
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	if r := do(t, "POST", gw.URL+"/s/andre/plain/mcp", key, init); r.StatusCode != 404 {
		t.Errorf("a2a without mcp_export: %d, want 404", r.StatusCode)
	}
	if r := do(t, "POST", gw.URL+"/s/andre/echo/mcp", "", init); r.StatusCode != 401 {
		t.Errorf("no key: %d, want 401", r.StatusCode)
	}
	if r := do(t, "POST", gw.URL+"/s/andre/sick/mcp", key, init); r.StatusCode != 503 {
		t.Errorf("unhealthy: %d, want 503", r.StatusCode)
	}
}

func waitCall(t *testing.T, fs *fakeStore, method string) store.CallLog {
	t.Helper()
	for i := 0; i < 200; i++ {
		fs.mu.Lock()
		for _, c := range fs.calls {
			if c.Method == method {
				fs.mu.Unlock()
				return c
			}
		}
		fs.mu.Unlock()
		<-timeAfter()
	}
	t.Fatalf("no %q call in the log", method)
	return store.CallLog{}
}
