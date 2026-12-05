// gateway-client mostra como um agente (ou cliente externo) usa o gateway:
// descobre os serviços conectados e chama cada um pelo protocolo dele.
//
//	GATEWAY_URL=http://localhost:8080 GATEWAY_API_KEY=agw_... go run ./gateway-client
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

// keyTransport põe a API key do gateway em toda requisição.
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
	Summary      json.RawMessage `json:"summary"`
}

func main() {
	gateway := strings.TrimRight(env("GATEWAY_URL", "http://localhost:8080"), "/")
	key := os.Getenv("GATEWAY_API_KEY")
	if key == "" {
		log.Fatal("defina GATEWAY_API_KEY")
	}
	httpc := &http.Client{Transport: keyTransport{key}, Timeout: 30 * time.Second}
	ctx := context.Background()

	var disc struct {
		Consumer struct{ Namespace, Alias string } `json:"consumer"`
		Services []service                         `json:"services"`
	}
	mustGetJSON(httpc, gateway+"/api/v1/discovery", &disc)
	fmt.Printf("consumidor %s/%s enxerga %d serviço(s)\n", disc.Consumer.Namespace, disc.Consumer.Alias, len(disc.Services))

	failed := false
	for _, s := range disc.Services {
		name := s.Namespace + "/" + s.Alias
		var err error
		switch s.Type {
		case "a2a":
			err = callA2A(ctx, httpc, s, name)
		case "mcp":
			err = callMCP(ctx, httpc, s, name)
		case "rest":
			err = callREST(httpc, s, name)
		}
		if err != nil {
			failed = true
			fmt.Printf("  [%s] %s: ERRO %v\n", s.Type, name, err)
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
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("olá pelo gateway")),
	})
	if err != nil {
		return err
	}
	b, _ := json.Marshal(res)
	fmt.Printf("  [a2a] %s respondeu: %s\n", name, b)
	return nil
}

func callMCP(ctx context.Context, httpc *http.Client, s service, name string) error {
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-client", Version: "0.1.0"}, nil)
	// MCP_PROTOCOL_VERSION=2025-11-25 força a versão com sessão (Mcp-Session-Id).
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
	fmt.Printf("  [mcp] %s tem %d tool(s), protocolo %s\n", name, len(tools.Tools), session.InitializeResult().ProtocolVersion)
	if len(tools.Tools) > 0 && tools.Tools[0].Name == "somar" {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "somar", Arguments: map[string]any{"a": 2, "b": 3}})
		if err != nil {
			return err
		}
		b, _ := json.Marshal(res.StructuredContent)
		fmt.Printf("  [mcp] %s somar(2, 3) = %s\n", name, b)
	}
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
