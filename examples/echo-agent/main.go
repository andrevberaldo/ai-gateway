// echo-agent is a minimal A2A v1.0 agent (a2a-go) that returns the text it
// receives and says who called, from the X-Gateway-Caller header the gateway sends.
package main

import (
	"context"
	"iter"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

func main() {
	addr := env("ADDR", ":9001")
	publicURL := strings.TrimRight(env("PUBLIC_URL", "http://localhost:9001"), "/")

	card := &a2a.AgentCard{
		Name:        "Echo Agent",
		Description: "Returns the received message and says who called",
		Version:     "0.1.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface(publicURL+"/invoke", a2a.TransportProtocolJSONRPC),
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{{
			ID: "echo", Name: "Echo", Description: "Repeats the received text",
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
			caller := "unknown"
			for _, k := range []string{"X-Gateway-Caller", "x-gateway-caller"} {
				if v, ok := ec.ServiceParams.Get(k); ok && len(v) > 0 {
					caller = v[0]
				}
			}
			reply := "echo for " + caller + ": " + strings.Join(text, " ")
			yield(a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart(reply)), nil)
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor)))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	log.Printf("echo-agent on %s (card at %s%s)", addr, publicURL, a2asrv.WellKnownAgentCardPath)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
