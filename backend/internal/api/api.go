// Package api is the management REST API used by the panel, plus the service
// registration route and consumer discovery.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/proxy"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

const sessionCookie = "agw_session"

type API struct {
	Store        *store.Store
	Registry     *registry.Registry
	Proxy        *proxy.Proxy
	Sealer       *auth.Sealer
	SessionTTL   time.Duration
	CookieSecure bool
	Log          *slog.Logger
	Live         *obs.Live // optional: live call rates kept by the proxy
	Health       *registry.HealthChecker
}

type ctxKey struct{}

func userFrom(ctx context.Context) *store.User {
	u, _ := ctx.Value(ctxKey{}).(*store.User)
	return u
}

// user requires a valid session.
func (a *API) user(h func(w http.ResponseWriter, r *http.Request, u *store.User) error) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			return httpx.ErrUnauthorized
		}
		u, err := a.Store.GetSessionUser(r.Context(), auth.HashToken(c.Value))
		if errors.Is(err, store.ErrNotFound) {
			return httpx.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		return h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u)), &u)
	})
}

// admin requires an administrator session.
func (a *API) admin(h func(w http.ResponseWriter, r *http.Request, u *store.User) error) http.Handler {
	return a.user(func(w http.ResponseWriter, r *http.Request, u *store.User) error {
		if !u.IsAdmin() {
			return httpx.ErrForbidden
		}
		return h(w, r, u)
	})
}

func (a *API) Register(mux *http.ServeMux) {
	// Services and consumers (no session).
	mux.Handle("POST /api/v1/services/register", httpx.Handler(a.registerService))
	mux.Handle("GET /api/v1/discovery", httpx.Handler(a.discovery))

	// Session.
	mux.Handle("POST /api/v1/auth/login", httpx.Handler(a.login))
	mux.Handle("POST /api/v1/auth/logout", httpx.Handler(a.logout))
	mux.Handle("GET /api/v1/auth/me", a.user(a.me))

	// Services.
	mux.Handle("GET /api/v1/services", a.user(a.listServices))
	mux.Handle("POST /api/v1/services", a.user(a.createService))
	mux.Handle("GET /api/v1/services/{id}", a.user(a.getService))
	mux.Handle("PATCH /api/v1/services/{id}", a.user(a.patchService))
	mux.Handle("DELETE /api/v1/services/{id}", a.user(a.deleteService))
	mux.Handle("POST /api/v1/services/{id}/refresh", a.user(a.refreshService))
	mux.Handle("POST /api/v1/services/{id}/credentials", a.user(a.serviceCredentials))
	mux.Handle("GET /api/v1/services/{id}/graph", a.user(a.serviceGraph))
	mux.Handle("GET /api/v1/services/{id}/health", a.user(a.serviceHealth))
	mux.Handle("POST /api/v1/services/{id}/health/check", a.user(a.checkServiceHealth))

	// External clients.
	mux.Handle("GET /api/v1/clients", a.user(a.listClients))
	mux.Handle("POST /api/v1/clients", a.user(a.createClient))
	mux.Handle("PATCH /api/v1/clients/{id}", a.user(a.patchClient))
	mux.Handle("DELETE /api/v1/clients/{id}", a.user(a.deleteClient))
	mux.Handle("POST /api/v1/clients/{id}/credentials", a.user(a.rotateClientKey))

	// Connections.
	mux.Handle("GET /api/v1/connections", a.user(a.listConnections))
	mux.Handle("POST /api/v1/connections", a.user(a.createConnection))
	mux.Handle("PATCH /api/v1/connections/{id}", a.user(a.patchConnection))
	mux.Handle("DELETE /api/v1/connections/{id}", a.user(a.deleteConnection))

	// Global graph, call log, tokens and users.
	mux.Handle("GET /api/v1/graph", a.user(a.globalGraph))
	mux.Handle("GET /api/v1/calls", a.user(a.listCalls))
	mux.Handle("GET /api/v1/stats", a.user(a.stats))
	mux.Handle("GET /api/v1/stats/live", a.user(a.liveStats))
	mux.Handle("GET /api/v1/registration-tokens", a.admin(a.listTokens))
	mux.Handle("POST /api/v1/registration-tokens", a.admin(a.createToken))
	mux.Handle("DELETE /api/v1/registration-tokens/{id}", a.admin(a.revokeToken))
	mux.Handle("GET /api/v1/users", a.admin(a.listUsers))
	mux.Handle("POST /api/v1/users", a.admin(a.createUser))
}

// mapStoreErr maps database errors to HTTP responses.
func mapStoreErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return httpx.ErrNotFound
	case errors.Is(err, store.ErrNameTaken):
		return httpx.Conflict(err.Error())
	case errors.Is(err, store.ErrConflict):
		return httpx.Conflict("already exists")
	}
	return err
}
