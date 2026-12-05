// calc-mcp is a minimal MCP server (official go-sdk) with an "add" tool,
// served over Streamable HTTP at /mcp.
//
// It runs stateless by default, which enables the 2026-07-28 revision (and still
// accepts 2025-11-25 clients). With MCP_STATELESS=false it becomes a stateful
// server (Mcp-Session-Id), 2025-11-25 and earlier only.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type AddIn struct {
	A float64 `json:"a" jsonschema:"first addend"`
	B float64 `json:"b" jsonschema:"second addend"`
}

type AddOut struct {
	Result float64 `json:"result"`
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9002"
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "calc-mcp", Version: "0.1.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "add", Description: "Adds two numbers"},
		func(_ context.Context, _ *mcp.CallToolRequest, in AddIn) (*mcp.CallToolResult, AddOut, error) {
			out := AddOut{Result: in.A + in.B}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprint(out.Result)}}}, out, nil
		})
	stateless := os.Getenv("MCP_STATELESS") != "false"
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: stateless})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/mcp", handler)
	log.Printf("calc-mcp on %s/mcp (stateless=%v)", addr, stateless)
	log.Fatal(http.ListenAndServe(addr, mux))
}
