// Comando gateway sobe o gateway de serviços de IA: proxy A2A/MCP/REST,
// registro de serviços e API de gestão do painel.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/api"
	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/config"
	"github.com/andrevberaldo/ai-gateway/backend/internal/netguard"
	"github.com/andrevberaldo/ai-gateway/backend/internal/proxy"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("gateway encerrado com erro", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	if err := bootstrapAdmin(ctx, db, cfg, log); err != nil {
		return err
	}

	sealer := auth.NewSealer(cfg.SecretKey)
	if cfg.AllowPrivateNetworks {
		log.Warn("ALLOW_PRIVATE_NETWORKS=true: o gateway aceita destinos em rede privada (use só em desenvolvimento)")
	}
	reg := &registry.Registry{
		Store:     db,
		Fetcher:   &registry.Fetcher{HTTP: netguard.Client(cfg.AllowPrivateNetworks, 20*time.Second)},
		Sealer:    sealer,
		PublicURL: cfg.PublicURL,
		Log:       log,
	}
	px := &proxy.Proxy{
		Store: db, Sealer: sealer, Transport: netguard.Transport(cfg.AllowPrivateNetworks),
		PublicURL: cfg.PublicURL, Log: log,
	}
	a := &api.API{
		Store: db, Registry: reg, Proxy: px, Sealer: sealer,
		SessionTTL: cfg.SessionTTL, CookieSecure: cfg.CookieSecure, Log: log,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	a.Register(mux)
	px.Register(mux)

	go reg.RunRefresher(ctx, cfg.RefreshInterval)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           logRequests(log, mux),
		ReadHeaderTimeout: 10 * time.Second,
		// Sem WriteTimeout: streams SSE de A2A e MCP podem durar minutos.
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("gateway no ar", "addr", cfg.Addr, "public_url", cfg.PublicURL)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func bootstrapAdmin(ctx context.Context, db *store.Store, cfg config.Config, log *slog.Logger) error {
	n, err := db.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	if cfg.BootstrapAdminEmail == "" || cfg.BootstrapAdminPassword == "" {
		log.Warn("nenhum usuário cadastrado; defina BOOTSTRAP_ADMIN_EMAIL e BOOTSTRAP_ADMIN_PASSWORD para criar o admin")
		return nil
	}
	if !api.ValidHandle(cfg.BootstrapAdminHandle) {
		return errors.New("BOOTSTRAP_ADMIN_HANDLE inválido")
	}
	hash, err := auth.HashPassword(cfg.BootstrapAdminPassword)
	if err != nil {
		return err
	}
	if _, err := db.CreateUser(ctx, cfg.BootstrapAdminEmail, cfg.BootstrapAdminHandle, hash, "admin"); err != nil {
		return err
	}
	log.Info("usuário admin criado", "email", cfg.BootstrapAdminEmail, "namespace", cfg.BootstrapAdminHandle)
	return nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(c int) { s.status = c; s.ResponseWriter.WriteHeader(c) }
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		log.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}
