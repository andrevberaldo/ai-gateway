// crm-api é uma API REST mínima com OpenAPI 3.0, para testar o tipo rest.
// Exige o header X-CRM-Key quando CRM_KEY estiver definido, para mostrar a
// credencial de saída do gateway.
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

type Cliente struct {
	ID   string `json:"id"`
	Nome string `json:"nome"`
}

var clientes = map[string]Cliente{"1": {"1", "Acme"}, "2": {"2", "Globex"}}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9003"
	}
	key := os.Getenv("CRM_KEY")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(spec)
	})
	protected := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if key != "" && r.Header.Get("X-CRM-Key") != key {
				http.Error(w, "credencial inválida", http.StatusUnauthorized)
				return
			}
			w.Header().Set("X-Seen-Caller", r.Header.Get("X-Gateway-Caller"))
			h(w, r)
		}
	}
	mux.HandleFunc("GET /clientes", protected(func(w http.ResponseWriter, _ *http.Request) {
		list := make([]Cliente, 0, len(clientes))
		for _, c := range clientes {
			list = append(list, c)
		}
		writeJSON(w, list)
	}))
	mux.HandleFunc("GET /clientes/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		c, ok := clientes[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, c)
	}))
	log.Printf("crm-api em %s (OpenAPI em /openapi.yaml)", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
