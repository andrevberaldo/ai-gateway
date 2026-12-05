package registry

import (
	"encoding/json"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
)

func TestValidAlias(t *testing.T) {
	for alias, want := range map[string]bool{
		"faturamento": true, "crm-mcp": true, "a1b": true,
		"ab": false, "-abc": false, "abc-": false, "Abc": false, "a_b_c": false,
		"a2345678901234567890123456789012345678901": false, // 41 caracteres
		"a234567890123456789012345678901234567890":  true,  // 40 caracteres
	} {
		if got := ValidAlias(alias); got != want {
			t.Errorf("ValidAlias(%q) = %v, esperado %v", alias, got, want)
		}
	}
}

func TestParseOpenAPIYAML(t *testing.T) {
	doc := []byte(`
openapi: 3.0.3
info: {title: CRM, version: "1.0"}
paths:
  /clientes/{id}:
    get: {operationId: obterCliente, summary: Busca um cliente}
    delete: {operationId: removerCliente}
  /clientes:
    post: {operationId: criarCliente}
`)
	f, err := ParseOpenAPI(doc)
	if err != nil {
		t.Fatal(err)
	}
	var sum restSummary
	if err := json.Unmarshal(f.Summary, &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Title != "CRM" || len(sum.Operations) != 3 {
		t.Fatalf("resumo inesperado: %+v", sum)
	}
	if sum.Operations[0].Path != "/clientes" || sum.Operations[0].Method != "POST" {
		t.Errorf("ordem inesperada: %+v", sum.Operations)
	}
}

func TestParseOpenAPIRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"swagger 2":   `{"swagger":"2.0","paths":{"/a":{"get":{}}}}`,
		"sem paths":   `{"openapi":"3.1.0","info":{"title":"x"}}`,
		"sem método":  `{"openapi":"3.1.0","paths":{"/a":{"parameters":[]}}}`,
		"não é texto": "\x00\x01",
	} {
		if _, err := ParseOpenAPI([]byte(doc)); err == nil {
			t.Errorf("%s: deveria ser recusado", name)
		}
	}
}

func TestJSONRPCInterface(t *testing.T) {
	card := &a2a.AgentCard{SupportedInterfaces: []*a2a.AgentInterface{
		{URL: "https://x/grpc", ProtocolBinding: a2a.TransportProtocolGRPC, ProtocolVersion: a2a.Version},
		{URL: "https://x/old", ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: "0.3"},
		{URL: "https://x/rpc", ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: a2a.Version},
	}}
	i, err := JSONRPCInterface(card)
	if err != nil || i.URL != "https://x/rpc" {
		t.Fatalf("interface = %+v, err = %v", i, err)
	}
	card.SupportedInterfaces = card.SupportedInterfaces[:2]
	if _, err := JSONRPCInterface(card); err == nil {
		t.Error("card só com 0.3 deveria ser recusado")
	}
}
