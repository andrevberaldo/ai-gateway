// crm-api is a minimal REST API with OpenAPI 3.0, for testing the rest type.
// It requires the X-CRM-Key header when CRM_KEY is set, to show the gateway's
// outbound credential.
package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
)

//go:embed openapi.yaml
var spec []byte

type Customer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var customers = map[string]Customer{"1": {"1", "Acme"}, "2": {"2", "Globex"}}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9003"
	}
	key := os.Getenv("CRM_KEY")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(spec)
	})
	protected := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if key != "" && r.Header.Get("X-CRM-Key") != key {
				http.Error(w, "invalid credential", http.StatusUnauthorized)
				return
			}
			w.Header().Set("X-Seen-Caller", r.Header.Get("X-Gateway-Caller"))
			h(w, r)
		}
	}
	mux.HandleFunc("GET /customers", protected(func(w http.ResponseWriter, _ *http.Request) {
		list := make([]Customer, 0, len(customers))
		for _, c := range customers {
			list = append(list, c)
		}
		writeJSON(w, list)
	}))
	mux.HandleFunc("GET /customers/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		c, ok := customers[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, c)
	}))
	log.Printf("crm-api on %s (OpenAPI at /openapi.yaml)", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
