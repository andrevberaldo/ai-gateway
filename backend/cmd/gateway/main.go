// Command gateway runs the AI services gateway: the A2A/MCP/REST proxy,
// the service registry and the panel's management API.
package main

import (
	"context"
	"crypto/subtle"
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
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/proxy"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err == nil {
		log = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(cfg.LogLevel)}))
		err = run(log, cfg)
	}
	if err != nil {
		log.Error("gateway stopped with an error", "err", err)
		os.Exit(1)
	}
}

func parseLevel(s string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(s)); err != nil {
		return slog.LevelInfo
	}
	return l
}

func run(log *slog.Logger, cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	metrics := obs.NewMetrics()
	live := obs.NewLive()

	db, err := store.Open(ctx, cfg.DatabaseURL, cfg.DatabaseSchema)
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

	metrics.RegisterPool(db.PoolStat)

	sealer := auth.NewSealer(cfg.SecretKey)
	if cfg.AllowPrivateNetworks {
		log.Warn("ALLOW_PRIVATE_NETWORKS=true: the gateway accepts private network targets (development only)")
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
		PublicURL: cfg.PublicURL, Log: log, Metrics: metrics, Live: live, RetryAfter: cfg.HealthInterval,
	}
	health := &registry.HealthChecker{
		Store: db, HTTP: netguard.Client(cfg.AllowPrivateNetworks, cfg.HealthTimeout), Sealer: sealer,
		Metrics: metrics, Log: log, Interval: cfg.HealthInterval, Threshold: cfg.HealthThreshold,
	}
	a := &api.API{
		Store: db, Registry: reg, Proxy: px, Sealer: sealer,
		SessionTTL: cfg.SessionTTL, CookieSecure: cfg.CookieSecure, Log: log, Live: live, Health: health,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("GET /metrics", metricsAuth(cfg.MetricsToken, metrics.Handler()))
	a.Register(mux)
	px.Register(mux)

	go reg.RunRefresher(ctx, cfg.RefreshInterval)
	go health.Run(ctx)
	go pruneCallLog(ctx, db, cfg.CallLogRetention, log)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           obs.Middleware(log, metrics, mux),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: A2A and MCP SSE streams can last for minutes.
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("gateway listening", "addr", cfg.Addr, "public_url", cfg.PublicURL)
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
		log.Warn("no users found; set BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD to create the admin")
		return nil
	}
	if !api.ValidHandle(cfg.BootstrapAdminHandle) {
		return errors.New("invalid BOOTSTRAP_ADMIN_HANDLE")
	}
	hash, err := auth.HashPassword(cfg.BootstrapAdminPassword)
	if err != nil {
		return err
	}
	if _, err := db.CreateUser(ctx, cfg.BootstrapAdminEmail, cfg.BootstrapAdminHandle, hash, "admin"); err != nil {
		return err
	}
	log.Info("admin user created", "email", cfg.BootstrapAdminEmail, "namespace", cfg.BootstrapAdminHandle)
	return nil
}

// metricsAuth protects /metrics with a bearer token when one is configured.
// The panel's nginx does not forward /metrics, so on Railway the endpoint is
// only reachable over the private network anyway.
func metricsAuth(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// pruneCallLog deletes call log rows and health checks older than the retention, once an hour.
func pruneCallLog(ctx context.Context, db *store.Store, retention time.Duration, log *slog.Logger) {
	if retention <= 0 {
		return
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		n, err := db.DeleteCallsBefore(ctx, time.Now().Add(-retention))
		if err == nil {
			var h int64
			h, err = db.DeleteHealthChecksBefore(ctx, time.Now().Add(-retention))
			n += h
		}
		if err != nil && ctx.Err() == nil {
			log.Error("pruning call log and health checks", "err", err)
		} else if n > 0 {
			log.Info("call log and health checks pruned", "deleted", n, "retention", retention.String())
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
