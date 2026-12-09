package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/proxy"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// ---------- registration and discovery ----------

func (a *API) registerService(w http.ResponseWriter, r *http.Request) error {
	var in registry.RegisterInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	res, err := a.Registry.RegisterWithToken(r.Context(), in)
	if err != nil {
		return mapStoreErr(err)
	}
	a.Health.CheckSoon(res.Service)
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, res)
	return nil
}

type discoveryItem struct {
	Namespace   string            `json:"namespace"`
	Alias       string            `json:"alias"`
	Type        store.ServiceType `json:"type"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Status      string            `json:"status"`
	Health      string            `json:"health"` // available | unavailable; only available services take calls
	URL         string            `json:"url"`
	CardURL     string            `json:"agent_card_url,omitempty"`
	MCPURL      string            `json:"mcp_url,omitempty"` // MCP facade of an A2A agent with mcp_export
	Summary     json.RawMessage   `json:"summary"`
}

func (a *API) discovery(w http.ResponseWriter, r *http.Request) error {
	consumer, err := a.Proxy.Authenticate(r)
	if err != nil {
		return err
	}
	typ := r.URL.Query().Get("type")
	if typ != "" && !store.ServiceType(typ).Valid() {
		return httpx.BadRequest("type must be a2a, mcp or rest")
	}
	items, err := a.Store.ListReachable(r.Context(), consumer.Kind, consumer.ID, typ)
	if err != nil {
		return err
	}
	external := proxy.FromInternet(r)
	out := make([]discoveryItem, 0, len(items))
	for _, s := range items {
		if external && !s.Public {
			continue // private services only show up on the private network
		}
		it := discoveryItem{
			Namespace: s.Namespace, Alias: s.Alias, Type: s.Type, Name: s.Name,
			Description: s.Description, Status: s.Status, Health: s.HealthStatus, URL: a.Registry.GatewayURL(s.Service), Summary: s.Summary,
		}
		if s.Type == store.TypeREST {
			it.URL += "/" // operations live under .../rest/
		}
		if s.Type == store.TypeA2A {
			it.CardURL = a.Registry.PublicURL + "/s/" + s.Namespace + "/" + s.Alias + "/.well-known/agent-card.json"
			it.MCPURL = a.Registry.MCPURL(s.Service)
		}
		out = append(out, it)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"consumer": consumer, "services": out})
	return nil
}

// ---------- session ----------

func (a *API) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	u, err := a.Store.GetUserByEmail(r.Context(), in.Email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, in.Password) {
		return httpx.NewError(http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	}
	token, hash := auth.NewOpaqueToken()
	expires := time.Now().Add(a.SessionTTL)
	if err := a.Store.CreateSession(r.Context(), hash, u.ID, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: a.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = a.Store.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) me(w http.ResponseWriter, _ *http.Request, u *store.User) error {
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

// ---------- services ----------

func canManage(u *store.User, ownerID string) bool { return u.IsAdmin() || u.ID == ownerID }

func (a *API) listServices(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	q := r.URL.Query()
	svcs, err := a.Store.ListServices(r.Context(), store.ServiceFilter{
		Type: q.Get("type"), Status: q.Get("status"), Namespace: q.Get("namespace"),
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, svcs)
	return nil
}

func (a *API) createService(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var in registry.RegisterInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	res, err := a.Registry.RegisterByUser(r.Context(), *u, in)
	if err != nil {
		return mapStoreErr(err)
	}
	a.Health.CheckSoon(res.Service)
	httpx.JSON(w, http.StatusCreated, res)
	return nil
}

func (a *API) loadService(r *http.Request) (store.Service, error) {
	s, err := a.Store.GetService(r.Context(), r.PathValue("id"))
	return s, mapStoreErr(err)
}

func (a *API) getService(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	desc, err := a.Store.GetCurrentDescriptor(r.Context(), svc.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	history, err := a.Store.ListDescriptors(r.Context(), svc.ID)
	if err != nil {
		return err
	}
	for i := range history {
		history[i].Body = nil // history shows metadata only
	}
	_, outErr := a.Store.GetOutboundCredential(r.Context(), svc.ID)
	hasKey, err := a.Store.HasInboundKey(r.Context(), store.KindService, svc.ID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"service":             svc,
		"gateway_url":         a.Registry.GatewayURL(svc),
		"mcp_url":             a.Registry.MCPURL(svc),
		"descriptor":          desc,
		"history":             history,
		"has_outbound_auth":   outErr == nil,
		"has_inbound_api_key": hasKey,
	})
	return nil
}

var validServiceStatus = map[string]bool{store.StatusPending: true, store.StatusActive: true, store.StatusDisabled: true}

func (a *API) patchService(w http.ResponseWriter, r *http.Request, u *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	if !canManage(u, svc.OwnerUserID) {
		return httpx.ErrForbidden
	}
	var in struct {
		Name      *string `json:"name"`
		Alias     *string `json:"alias"`
		Status    *string `json:"status"`
		HealthURL *string `json:"health_url"`
		MCPExport *bool   `json:"mcp_export"`
		Public    *bool   `json:"public"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.MCPExport != nil && *in.MCPExport && svc.Type != store.TypeA2A {
		return httpx.BadRequest("mcp_export is only available for a2a services")
	}
	if in.HealthURL != nil {
		h, err := registry.NormalizeHealthURL(*in.HealthURL)
		if err != nil {
			return err
		}
		in.HealthURL = &h
	}
	if in.Alias != nil && !registry.ValidAlias(*in.Alias) {
		return httpx.BadRequest("invalid alias")
	}
	if in.Status != nil {
		if !validServiceStatus[*in.Status] {
			return httpx.BadRequest("status must be pending, active or disabled")
		}
		// Only an admin approves; the owner can disable their own service.
		if *in.Status != store.StatusDisabled && !u.IsAdmin() {
			return httpx.ErrForbidden
		}
	}
	var out store.Service
	err = a.Store.InTx(r.Context(), func(q *store.Queries) error {
		out, err = q.PatchService(r.Context(), svc, store.ServicePatch{Name: in.Name, Alias: in.Alias, Status: in.Status,
			HealthURL: in.HealthURL, MCPExport: in.MCPExport, Public: in.Public})
		return err
	})
	if err != nil {
		return mapStoreErr(err)
	}
	if in.HealthURL != nil || in.Status != nil {
		a.Health.CheckSoon(out)
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (a *API) deleteService(w http.ResponseWriter, r *http.Request, u *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	if !canManage(u, svc.OwnerUserID) {
		return httpx.ErrForbidden
	}
	if err := a.Store.InTx(r.Context(), func(q *store.Queries) error { return q.DeleteService(r.Context(), svc) }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) refreshService(w http.ResponseWriter, r *http.Request, u *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	if !canManage(u, svc.OwnerUserID) {
		return httpx.ErrForbidden
	}
	if err := a.Registry.Refresh(r.Context(), svc); err != nil {
		return httpx.NewError(http.StatusUnprocessableEntity, "refresh_failed", err.Error())
	}
	svc, err = a.Store.GetService(r.Context(), svc.ID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, svc)
	return nil
}

// serviceCredentials rotates the agent's API key or replaces the outbound credential.
func (a *API) serviceCredentials(w http.ResponseWriter, r *http.Request, u *store.User) error {
	svc, err := a.loadService(r)
	if err != nil {
		return err
	}
	if !canManage(u, svc.OwnerUserID) {
		return httpx.ErrForbidden
	}
	var in struct {
		Kind       string `json:"kind"` // inbound_api_key | outbound_bearer | outbound_header | outbound_none
		HeaderName string `json:"header_name"`
		Value      string `json:"value"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	switch in.Kind {
	case store.CredInboundAPIKey:
		if svc.Type != store.TypeA2A {
			return httpx.BadRequest("only A2A agents have a consumer API key")
		}
		key, prefix, hash := auth.NewAPIKey()
		if err := a.Store.ReplaceInboundKey(r.Context(), store.KindService, svc.ID, prefix, hash); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"api_key": key})
		return nil
	case store.CredOutboundBearer, store.CredOutboundHeader:
		if in.Value == "" || (in.Kind == store.CredOutboundHeader && in.HeaderName == "") {
			return httpx.BadRequest("value (and header_name, for outbound_header) are required")
		}
		var header *string
		if in.Kind == store.CredOutboundHeader {
			header = &in.HeaderName
		}
		err = a.Store.SetOutboundCredential(r.Context(), svc.ID, in.Kind, a.Sealer.Seal(in.Value), header)
	case "outbound_none":
		err = a.Store.SetOutboundCredential(r.Context(), svc.ID, "", nil, nil)
	default:
		return httpx.BadRequest("invalid kind")
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- external clients ----------

func (a *API) listClients(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	cs, err := a.Store.ListClients(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, cs)
	return nil
}

func (a *API) createClient(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var in struct {
		Alias string `json:"alias"`
		Name  string `json:"name"`
		Kind  string `json:"kind"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !registry.ValidAlias(in.Alias) {
		return httpx.BadRequest("invalid alias")
	}
	if in.Kind != "app" && in.Kind != "user" {
		return httpx.BadRequest("kind must be app or user")
	}
	if in.Name == "" {
		in.Name = in.Alias
	}
	var c store.Client
	key, prefix, hash := auth.NewAPIKey()
	err := a.Store.InTx(r.Context(), func(q *store.Queries) error {
		var err error
		if c, err = q.CreateClient(r.Context(), u.Handle, in.Alias, in.Name, in.Kind, u.ID); err != nil {
			return err
		}
		return q.ReplaceInboundKey(r.Context(), store.KindClient, c.ID, prefix, hash)
	})
	if err != nil {
		return mapStoreErr(err)
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"client": c, "api_key": key})
	return nil
}

func (a *API) loadClient(r *http.Request, u *store.User) (store.Client, error) {
	c, err := a.Store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		return c, mapStoreErr(err)
	}
	if !canManage(u, c.OwnerUserID) {
		return c, httpx.ErrForbidden
	}
	return c, nil
}

func (a *API) patchClient(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, err := a.loadClient(r, u)
	if err != nil {
		return err
	}
	var in struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "disabled" {
		return httpx.BadRequest("status must be active or disabled")
	}
	out, err := a.Store.PatchClient(r.Context(), c, in.Name, in.Status)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (a *API) deleteClient(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, err := a.loadClient(r, u)
	if err != nil {
		return err
	}
	if err := a.Store.InTx(r.Context(), func(q *store.Queries) error { return q.DeleteClient(r.Context(), c) }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) rotateClientKey(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, err := a.loadClient(r, u)
	if err != nil {
		return err
	}
	key, prefix, hash := auth.NewAPIKey()
	if err := a.Store.ReplaceInboundKey(r.Context(), store.KindClient, c.ID, prefix, hash); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"api_key": key})
	return nil
}

// ---------- connections ----------

func (a *API) listConnections(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	q := r.URL.Query()
	cs, err := a.Store.ListConnections(r.Context(), store.ConnectionFilter{
		ConsumerKind: q.Get("consumer_kind"), ConsumerID: q.Get("consumer_id"), TargetID: q.Get("target_id"),
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, cs)
	return nil
}

// consumerOwner returns the consumer's owner and checks that it can consume.
func (a *API) consumerOwner(r *http.Request, kind, id string) (string, error) {
	switch kind {
	case store.KindService:
		s, err := a.Store.GetService(r.Context(), id)
		if err != nil {
			return "", mapStoreErr(err)
		}
		if s.Type != store.TypeA2A {
			return "", httpx.BadRequest("only A2A agents consume services")
		}
		return s.OwnerUserID, nil
	case store.KindClient:
		c, err := a.Store.GetClient(r.Context(), id)
		if err != nil {
			return "", mapStoreErr(err)
		}
		return c.OwnerUserID, nil
	}
	return "", httpx.BadRequest("consumer_kind must be service or client")
}

func (a *API) createConnection(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var in struct {
		ConsumerKind    string `json:"consumer_kind"`
		ConsumerID      string `json:"consumer_id"`
		TargetServiceID string `json:"target_service_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	owner, err := a.consumerOwner(r, in.ConsumerKind, in.ConsumerID)
	if err != nil {
		return err
	}
	// A user creates connections from their own consumers.
	if !canManage(u, owner) {
		return httpx.ErrForbidden
	}
	if in.ConsumerKind == store.KindService && in.ConsumerID == in.TargetServiceID {
		return httpx.BadRequest("an agent cannot connect to itself")
	}
	if _, err := a.Store.GetService(r.Context(), in.TargetServiceID); err != nil {
		return mapStoreErr(err)
	}
	c, err := a.Store.CreateConnection(r.Context(), in.ConsumerKind, in.ConsumerID, in.TargetServiceID, u.ID)
	if err != nil {
		return mapStoreErr(err)
	}
	httpx.JSON(w, http.StatusCreated, c)
	return nil
}

func (a *API) loadConnection(r *http.Request, u *store.User) (store.Connection, error) {
	c, err := a.Store.GetConnection(r.Context(), r.PathValue("id"))
	if err != nil {
		return c, mapStoreErr(err)
	}
	owner, err := a.consumerOwner(r, c.ConsumerKind, c.ConsumerID)
	if err != nil {
		return c, err
	}
	if !canManage(u, owner) {
		return c, httpx.ErrForbidden
	}
	return c, nil
}

func (a *API) patchConnection(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, err := a.loadConnection(r, u)
	if err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != "active" && in.Status != "inactive" {
		return httpx.BadRequest("status must be active or inactive")
	}
	out, err := a.Store.SetConnectionStatus(r.Context(), c.ID, in.Status)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (a *API) deleteConnection(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, err := a.loadConnection(r, u)
	if err != nil {
		return err
	}
	if err := a.Store.DeleteConnection(r.Context(), c.ID); err != nil {
		return mapStoreErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- log ----------

func (a *API) listCalls(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	calls, err := a.Store.ListCalls(r.Context(), store.CallFilter{
		ServiceID: q.Get("service_id"), ConnectionID: q.Get("connection_id"), Protocol: q.Get("protocol"), Limit: limit,
		TraceID: q.Get("trace_id"), FailedOnly: q.Get("failed") == "true",
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, calls)
	return nil
}

// ---------- registration tokens ----------

func (a *API) listTokens(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	ts, err := a.Store.ListRegistrationTokens(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, ts)
	return nil
}

func (a *API) createToken(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var in struct {
		Description    string   `json:"description"`
		OwnerUserID    string   `json:"owner_user_id"`
		AllowedTypes   []string `json:"allowed_types"`
		AutoApprove    bool     `json:"auto_approve"`
		SingleUse      *bool    `json:"single_use"`
		ExpiresInHours int      `json:"expires_in_hours"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.OwnerUserID == "" {
		in.OwnerUserID = u.ID
	}
	if len(in.AllowedTypes) == 0 {
		in.AllowedTypes = []string{"a2a", "mcp", "rest"}
	}
	for _, t := range in.AllowedTypes {
		if !store.ServiceType(t).Valid() {
			return httpx.BadRequest("allowed_types accepts a2a, mcp and rest")
		}
	}
	if _, err := a.Store.GetUserByID(r.Context(), in.OwnerUserID); err != nil {
		return mapStoreErr(err)
	}
	single := true
	if in.SingleUse != nil {
		single = *in.SingleUse
	}
	var expires *time.Time
	if in.ExpiresInHours > 0 {
		t := time.Now().Add(time.Duration(in.ExpiresInHours) * time.Hour)
		expires = &t
	}
	token, hash := auth.NewOpaqueToken()
	t, err := a.Store.CreateRegistrationToken(r.Context(), store.NewRegistrationToken{
		TokenHash: hash, Description: in.Description, OwnerUserID: in.OwnerUserID, AllowedTypes: in.AllowedTypes,
		AutoApprove: in.AutoApprove, SingleUse: single, ExpiresAt: expires,
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"token": token, "registration_token": t})
	return nil
}

func (a *API) revokeToken(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	if err := a.Store.RevokeRegistrationToken(r.Context(), r.PathValue("id")); err != nil {
		return mapStoreErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- users ----------

var handleRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$`)

func (a *API) listUsers(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	us, err := a.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, us)
	return nil
}

func (a *API) createUser(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	var in struct {
		Email    string `json:"email"`
		Handle   string `json:"handle"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !handleRe.MatchString(in.Handle) {
		return httpx.BadRequest("invalid handle (namespace): use a-z, 0-9 and hyphens")
	}
	if in.Role != "admin" && in.Role != "user" {
		return httpx.BadRequest("role must be admin or user")
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return httpx.BadRequest(err.Error())
	}
	u, err := a.Store.CreateUser(r.Context(), in.Email, in.Handle, hash, in.Role)
	if err != nil {
		return mapStoreErr(err)
	}
	httpx.JSON(w, http.StatusCreated, u)
	return nil
}

// ValidHandle is used when bootstrapping the admin.
func ValidHandle(h string) bool { return handleRe.MatchString(h) }
