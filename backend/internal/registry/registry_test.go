package registry

import (
	"encoding/json"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
)

func TestValidAlias(t *testing.T) {
	for alias, want := range map[string]bool{
		"billing": true, "crm-mcp": true, "a1b": true,
		"ab": false, "-abc": false, "abc-": false, "Abc": false, "a_b_c": false,
		"a2345678901234567890123456789012345678901": false, // 41 characters
		"a234567890123456789012345678901234567890":  true,  // 40 characters
	} {
		if got := ValidAlias(alias); got != want {
			t.Errorf("ValidAlias(%q) = %v, want %v", alias, got, want)
		}
	}
}

func TestParseOpenAPIYAML(t *testing.T) {
	doc := []byte(`
openapi: 3.0.3
info: {title: CRM, version: "1.0"}
paths:
  /customers/{id}:
    get: {operationId: getCustomer, summary: Gets a customer}
    delete: {operationId: deleteCustomer}
  /customers:
    post: {operationId: createCustomer}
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
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if sum.Operations[0].Path != "/customers" || sum.Operations[0].Method != "POST" {
		t.Errorf("unexpected order: %+v", sum.Operations)
	}
}

func TestParseOpenAPIRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"swagger 2": `{"swagger":"2.0","paths":{"/a":{"get":{}}}}`,
		"no paths":  `{"openapi":"3.1.0","info":{"title":"x"}}`,
		"no method": `{"openapi":"3.1.0","paths":{"/a":{"parameters":[]}}}`,
		"not text":  "\x00\x01",
	} {
		if _, err := ParseOpenAPI([]byte(doc)); err == nil {
			t.Errorf("%s: should be rejected", name)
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
		t.Error("card with only 0.3 should be rejected")
	}
}
