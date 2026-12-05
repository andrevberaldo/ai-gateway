// calc-mcp é um servidor MCP mínimo (go-sdk oficial) com a tool "somar",
// servido por Streamable HTTP em /mcp.
//
// Por padrão roda stateless, o que habilita a revisão 2026-07-28 (e continua
// aceitando clientes 2025-11-25). Com MCP_STATELESS=false vira um servidor com
// sessão (Mcp-Session-Id), só 2025-11-25 e anteriores.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type SomarIn struct {
	A float64 `json:"a" jsonschema:"primeira parcela"`
	B float64 `json:"b" jsonschema:"segunda parcela"`
}

type SomarOut struct {
	Resultado float64 `json:"resultado"`
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9002"
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "calc-mcp", Version: "0.1.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "somar", Description: "Soma dois números"},
		func(_ context.Context, _ *mcp.CallToolRequest, in SomarIn) (*mcp.CallToolResult, SomarOut, error) {
			out := SomarOut{Resultado: in.A + in.B}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprint(out.Resultado)}}}, out, nil
		})
	stateless := os.Getenv("MCP_STATELESS") != "false"
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: stateless})
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	log.Printf("calc-mcp em %s/mcp (stateless=%v)", addr, stateless)
	log.Fatal(http.ListenAndServe(addr, mux))
}
