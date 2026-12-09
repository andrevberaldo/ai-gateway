// gateway-client shows how an agent (or external client) uses the gateway:
// it discovers the connected services and calls each one over its protocol.
//
//	GATEWAY_URL=http://localhost:8080 GATEWAY_API_KEY=agw_... go run ./gateway-client
//
// With GATEWAY_ASK_ALIAS and GATEWAY_ASK it only sends that message to that A2A
// agent, over A2A and over its MCP facade (when it has one), and prints both replies.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// keyTransport adds the gateway API key to every request.
type keyTransport struct{ key string }

func (k keyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-API-Key", k.key)
	return http.DefaultTransport.RoundTrip(r)
}

type service struct {
	Namespace    string          `json:"namespace"`
	Alias        string          `json:"alias"`
	Type         string          `json:"type"`
	URL          string          `json:"url"`
	AgentCardURL string          `json:"agent_card_url"`
	MCPURL       string          `json:"mcp_url"` // MCP facade of an A2A agent with mcp_export
	Summary      json.RawMessage `json:"summary"`
}

func main() {
	gateway := strings.TrimRight(env("GATEWAY_URL", "http://localhost:8080"), "/")
	key := os.Getenv("GATEWAY_API_KEY")
	if key == "" {
		log.Fatal("set GATEWAY_API_KEY")
	}
	httpc := &http.Client{Transport: keyTransport{key}, Timeout: 30 * time.Second}
	ctx := context.Background()

	var disc struct {
		Consumer struct{ Namespace, Alias string } `json:"consumer"`
		Services []service                         `json:"services"`
	}
	mustGetJSON(httpc, gateway+"/api/v1/discovery", &disc)
	fmt.Printf("consumer %s/%s sees %d service(s)\n", disc.Consumer.Namespace, disc.Consumer.Alias, len(disc.Services))

	if alias := os.Getenv("GATEWAY_ASK_ALIAS"); alias != "" {
		for _, s := range disc.Services {
			if s.Alias == alias && s.Type == "a2a" {
				if err := ask(ctx, httpc, s, os.Getenv("GATEWAY_ASK")); err != nil {
					log.Fatal(err)
				}
				return
			}
		}
		log.Fatalf("A2A agent %q not found in discovery", alias)
	}

	failed := false
	for _, s := range disc.Services {
		name := s.Namespace + "/" + s.Alias
		var err error
		switch s.Type {
		case "a2a":
			err = callA2A(ctx, httpc, s, name)
			if err == nil && s.MCPURL != "" {
				err = callMCPFacade(ctx, httpc, s, name)
			}
		case "mcp":
			err = callMCP(ctx, httpc, s, name)
		case "rest":
			err = callREST(httpc, s, name)
		}
		if err != nil {
			failed = true
			fmt.Printf("  [%s] %s: ERROR %v\n", s.Type, name, err)
		}
	}
	if failed {
		os.Exit(1)
	}
}

func callA2A(ctx context.Context, httpc *http.Client, s service, name string) error {
	var card a2a.AgentCard
	if err := getJSON(httpc, s.AgentCardURL, &card); err != nil {
		return err
	}
	client, err := a2aclient.NewFromCard(ctx, &card, a2aclient.WithJSONRPCTransport(httpc))
	if err != nil {
		return err
	}
	res, err := client.SendMessage(ctx, &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("hello through the gateway")),
	})
	if err != nil {
		return err
	}
	b, _ := json.Marshal(res)
	fmt.Printf("  [a2a] %s replied: %s\n", name, b)
	return nil
}

// ask sends one message to an A2A agent and prints the full replies.
func ask(ctx context.Context, httpc *http.Client, s service, msg string) error {
	var card a2a.AgentCard
	if err := getJSON(httpc, s.AgentCardURL, &card); err != nil {
		return err
	}
	client, err := a2aclient.NewFromCard(ctx, &card, a2aclient.WithJSONRPCTransport(httpc))
	if err != nil {
		return err
	}
	res, err := client.SendMessage(ctx, &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(msg)),
	})
	if err != nil {
		return err
	}
	m, ok := res.(*a2a.Message)
	if !ok {
		return fmt.Errorf("expected a message, got %T", res)
	}
	fmt.Println("[a2a]")
	for _, p := range m.Parts {
		if t := p.Text(); t != "" {
			fmt.Println(t)
		} else if d := p.Data(); d != nil {
			b, _ := json.Marshal(d)
			fmt.Printf("[a2a data] %s\n", b)
		}
	}
	if s.MCPURL == "" {
		return nil
	}
	mc := mcp.NewClient(&mcp.Implementation{Name: "gateway-client", Version: "0.1.0"}, nil)
	session, err := mc.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.MCPURL, HTTPClient: httpc, MaxRetries: -1}, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	out, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "send_message", Arguments: map[string]any{"message": msg}})
	if err != nil {
		return err
	}
	if out.IsError || len(out.Content) == 0 {
		return fmt.Errorf("send_message failed: %+v", out.Content)
	}
	if text, _ := out.Content[0].(*mcp.TextContent); text != nil {
		fmt.Printf("[a2a as mcp]\n%s\n", text.Text)
	}
	return nil
}

func callMCP(ctx context.Context, httpc *http.Client, s service, name string) error {
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-client", Version: "0.1.0"}, nil)
	// MCP_PROTOCOL_VERSION=2025-11-25 forces the stateful version (Mcp-Session-Id).
	var opts *mcp.ClientSessionOptions
	if v := os.Getenv("MCP_PROTOCOL_VERSION"); v != "" {
		opts = &mcp.ClientSessionOptions{ProtocolVersion: v}
	}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.URL, HTTPClient: httpc, MaxRetries: -1}, opts)
	if err != nil {
		return err
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	fmt.Printf("  [mcp] %s has %d tool(s), protocol %s\n", name, len(tools.Tools), session.InitializeResult().ProtocolVersion)
	if len(tools.Tools) > 0 && tools.Tools[0].Name == "add" {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "add", Arguments: map[string]any{"a": 2, "b": 3}})
		if err != nil {
			return err
		}
		b, _ := json.Marshal(res.StructuredContent)
		fmt.Printf("  [mcp] %s add(2, 3) = %s\n", name, b)
	}
	return nil
}

// callMCPFacade talks to an A2A agent through the MCP server the gateway
// generates for it, as an MCP-only client (such as Claude) would.
func callMCPFacade(ctx context.Context, httpc *http.Client, s service, name string) error {
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.MCPURL, HTTPClient: httpc, MaxRetries: -1}, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "send_message", Arguments: map[string]any{"message": "hello via MCP"}})
	if err != nil {
		return err
	}
	if res.IsError || len(res.Content) == 0 {
		return fmt.Errorf("send_message failed: %+v", res.Content)
	}
	text, _ := res.Content[0].(*mcp.TextContent)
	if text == nil {
		return fmt.Errorf("send_message returned no text")
	}
	fmt.Printf("  [a2a as mcp] %s replied: %s\n", name, strings.SplitN(text.Text, "\n", 2)[0])
	return nil
}

func callREST(httpc *http.Client, s service, name string) error {
	var sum struct {
		Operations []struct{ Method, Path string } `json:"operations"`
	}
	_ = json.Unmarshal(s.Summary, &sum)
	for _, op := range sum.Operations {
		if op.Method != "GET" || strings.Contains(op.Path, "{") {
			continue
		}
		resp, err := httpc.Get(strings.TrimRight(s.URL, "/") + op.Path)
		if err != nil {
			return err
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("GET %s: %d %s", op.Path, resp.StatusCode, body)
		}
		fmt.Printf("  [rest] %s GET %s: %s", name, op.Path, body)
		return nil
	}
	return nil
}

func getJSON(c *http.Client, url string, v any) error {
	resp, err := c.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("GET %s: %d %s", url, resp.StatusCode, b)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func mustGetJSON(c *http.Client, url string, v any) {
	if err := getJSON(c, url, v); err != nil {
		log.Fatal(err)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
