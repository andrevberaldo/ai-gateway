// concierge is a small A2A v1.0 agent that consumes other services through the
// gateway. For every message it receives, it discovers what it is connected to,
// sends the text to each A2A agent and calls the "add" tool of each MCP server,
// and replies with what each one answered. All legs share the caller's trace.
//
// With AUTO_TRAFFIC_INTERVAL (for example 10s) it also does this on its own,
// so the panel shows traffic without anyone calling it.
//
//	ADDR=:9004 PUBLIC_URL=http://localhost:9004 GATEWAY_URL=http://localhost:8080 \
//	GATEWAY_API_KEY=agw_... AUTO_TRAFFIC_INTERVAL=10s go run ./concierge
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ctxKey struct{}

// gatewayTransport adds the API key and, when the context carries one, the
// caller's traceparent to every request sent to the gateway.
type gatewayTransport struct{ key string }

func (t gatewayTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-API-Key", t.key)
	if tp, ok := r.Context().Value(ctxKey{}).(string); ok && tp != "" {
		r.Header.Set("traceparent", tp)
	}
	return http.DefaultTransport.RoundTrip(r)
}

type service struct {
	Namespace    string `json:"namespace"`
	Alias        string `json:"alias"`
	Type         string `json:"type"`
	URL          string `json:"url"`
	AgentCardURL string `json:"agent_card_url"`
}

type concierge struct {
	gateway string
	httpc   *http.Client
}

func main() {
	addr := env("ADDR", ":9004")
	publicURL := strings.TrimRight(env("PUBLIC_URL", "http://localhost:9004"), "/")
	c := &concierge{gateway: strings.TrimRight(env("GATEWAY_URL", "http://localhost:8080"), "/")}
	key := os.Getenv("GATEWAY_API_KEY")
	if key == "" {
		log.Print("GATEWAY_API_KEY is empty: the concierge answers but cannot call anything until it is set")
	}
	c.httpc = &http.Client{Transport: gatewayTransport{key}, Timeout: 30 * time.Second}

	card := &a2a.AgentCard{
		Name:        "Concierge",
		Description: "Forwards each message to the agents and MCP servers it is connected to through the gateway",
		Version:     "0.1.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface(publicURL+"/invoke", a2a.TransportProtocolJSONRPC),
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []a2a.AgentSkill{{
			ID: "fan-out", Name: "Fan out", Description: "Asks every connected service and reports their answers",
			Tags: []string{"test"}, Examples: []string{"hello"},
		}},
	}

	executor := a2asrv.AgentExecutorFunc(func(ctx context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			var text []string
			if ec.Message != nil {
				for _, p := range ec.Message.Parts {
					if t := p.Text(); t != "" {
						text = append(text, t)
					}
				}
			}
			tp := ""
			for _, k := range []string{"traceparent", "Traceparent"} {
				if v, ok := ec.ServiceParams.Get(k); ok && len(v) > 0 {
					tp = v[0]
				}
			}
			if tp == "" {
				tp = newTraceparent()
			}
			reply := c.fanOut(context.WithValue(ctx, ctxKey{}, tp), strings.Join(text, " "))
			yield(a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart(reply)), nil)
		}
	})

	if d, err := time.ParseDuration(os.Getenv("AUTO_TRAFFIC_INTERVAL")); err == nil && d > 0 && key != "" {
		go func() {
			for range time.Tick(d) {
				ctx, cancel := context.WithTimeout(context.Background(), d+30*time.Second)
				out := c.fanOut(context.WithValue(ctx, ctxKey{}, newTraceparent()), "automatic traffic")
				cancel()
				log.Printf("auto traffic: %s", strings.ReplaceAll(out, "\n", " | "))
			}
		}()
		log.Printf("automatic traffic every %s", d)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor)))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	log.Printf("concierge on %s (card at %s%s, gateway %s)", addr, publicURL, a2asrv.WellKnownAgentCardPath, c.gateway)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// fanOut calls every service the concierge can see and returns one line per service.
func (c *concierge) fanOut(ctx context.Context, text string) string {
	var disc struct {
		Consumer struct{ Namespace, Alias string } `json:"consumer"`
		Services []service                         `json:"services"`
	}
	if err := c.getJSON(ctx, c.gateway+"/api/v1/discovery", &disc); err != nil {
		return "discovery failed: " + err.Error()
	}
	if len(disc.Services) == 0 {
		return "no connected services"
	}
	var lines []string
	for _, s := range disc.Services {
		name := s.Namespace + "/" + s.Alias
		if s.Namespace == disc.Consumer.Namespace && s.Alias == disc.Consumer.Alias {
			continue // never call itself
		}
		var out string
		var err error
		switch s.Type {
		case "a2a":
			out, err = c.callA2A(ctx, s, text)
		case "mcp":
			out, err = c.callMCP(ctx, s)
		default:
			continue
		}
		if err != nil {
			out = "ERROR " + err.Error()
		}
		lines = append(lines, fmt.Sprintf("[%s] %s: %s", s.Type, name, out))
	}
	return strings.Join(lines, "\n")
}

func (c *concierge) callA2A(ctx context.Context, s service, text string) (string, error) {
	var card a2a.AgentCard
	if err := c.getJSON(ctx, s.AgentCardURL, &card); err != nil {
		return "", err
	}
	client, err := a2aclient.NewFromCard(ctx, &card, a2aclient.WithJSONRPCTransport(c.httpc))
	if err != nil {
		return "", err
	}
	res, err := client.SendMessage(ctx, &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(text)),
	})
	if err != nil {
		return "", err
	}
	if m, ok := res.(*a2a.Message); ok {
		var parts []string
		for _, p := range m.Parts {
			if t := p.Text(); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, " "), nil
	}
	b, _ := json.Marshal(res)
	return string(b), nil
}

func (c *concierge) callMCP(ctx context.Context, s service) (string, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "concierge", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.URL, HTTPClient: c.httpc, MaxRetries: -1}, nil)
	if err != nil {
		return "", err
	}
	defer session.Close()
	a, b := time.Now().Second(), 7
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "add", Arguments: map[string]any{"a": a, "b": b}})
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(res.StructuredContent)
	return fmt.Sprintf("add(%d, %d) = %s", a, b, out), nil
}

func (c *concierge) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("GET %s: %d %s", url, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// newTraceparent starts a W3C trace so every leg of one fan-out shares a trace id.
func newTraceparent() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return "00-" + hex.EncodeToString(b[:16]) + "-" + hex.EncodeToString(b[16:]) + "-01"
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
