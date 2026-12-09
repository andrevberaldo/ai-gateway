// Package registry handles service registration (A2A, MCP and REST),
// descriptor validation and the periodic refresh.
package registry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/andrevberaldo/ai-gateway/backend/internal/auth"
	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

var aliasRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`)

// ValidAlias follows ^[a-z0-9-]{3,40}$, with no hyphen at either end.
func ValidAlias(a string) bool { return aliasRe.MatchString(a) }

// OutboundAuth is the credential the gateway uses to call the service.
type OutboundAuth struct {
	Kind       string `json:"kind"` // "bearer" ou "header"
	HeaderName string `json:"header_name,omitempty"`
	Value      string `json:"value"`
}

type RegisterInput struct {
	Type          store.ServiceType `json:"type"`
	Alias         string            `json:"alias"`
	URL           string            `json:"url"`
	DescriptorURL string            `json:"descriptor_url,omitempty"`
	// HealthURL is the health route: an absolute URL, or a path such as
	// "/healthz" on the service's host. Without it the service stays unavailable.
	HealthURL         string        `json:"health_url,omitempty"`
	Name              string        `json:"name,omitempty"`
	Description       string        `json:"description,omitempty"`
	RegistrationToken string        `json:"registration_token,omitempty"`
	OutboundAuth      *OutboundAuth `json:"outbound_auth,omitempty"`
	// MCPExport (A2A only) also publishes the agent as an MCP server at
	// /s/{ns}/{alias}/mcp. Left out, registering again keeps the current value.
	MCPExport *bool `json:"mcp_export,omitempty"`
	// Public exposes the service to the internet through the gateway. New
	// services start private; left out, registering again keeps the current value.
	Public *bool `json:"public,omitempty"`
}

type RegisterResult struct {
	Service store.Service `json:"service"`
	Created bool          `json:"created"`
	// APIKey is only set when a new key was issued (A2A agents).
	APIKey string `json:"api_key,omitempty"`
	// Gateway is the service's address through the gateway.
	Gateway string `json:"gateway_url"`
	// MCP is the address of the MCP facade (A2A agents with mcp_export).
	MCP string `json:"mcp_url,omitempty"`
}

type Registry struct {
	Store     *store.Store
	Fetcher   *Fetcher
	Sealer    *auth.Sealer
	PublicURL string
	Log       *slog.Logger
}

func (r *Registry) GatewayURL(s store.Service) string {
	return fmt.Sprintf("%s/s/%s/%s/%s", r.PublicURL, s.Namespace, s.Alias, s.Type)
}

// MCPURL is the address of the MCP facade of an A2A agent that exports MCP,
// or "" when the service has none.
func (r *Registry) MCPURL(s store.Service) string {
	if !s.ExportsMCP() {
		return ""
	}
	return fmt.Sprintf("%s/s/%s/%s/mcp", r.PublicURL, s.Namespace, s.Alias)
}

func normalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", httpx.BadRequest("url must be an absolute http(s) URL")
	}
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func (in *RegisterInput) validate() error {
	if !in.Type.Valid() {
		return httpx.BadRequest("type must be a2a, mcp or rest")
	}
	if !ValidAlias(in.Alias) {
		return httpx.BadRequest("invalid alias: use 3 to 40 characters a-z, 0-9 and hyphens")
	}
	var err error
	if in.URL, err = normalizeURL(in.URL); err != nil {
		return err
	}
	if in.Type == store.TypeREST {
		if in.DescriptorURL == "" {
			return httpx.BadRequest("descriptor_url (OpenAPI) is required for REST")
		}
		if in.DescriptorURL, err = normalizeURL(in.DescriptorURL); err != nil {
			return httpx.BadRequest("descriptor_url must be an absolute http(s) URL")
		}
	} else {
		in.DescriptorURL = ""
	}
	if in.HealthURL, err = NormalizeHealthURL(in.HealthURL); err != nil {
		return err
	}
	if in.MCPExport != nil && *in.MCPExport && in.Type != store.TypeA2A {
		return httpx.BadRequest("mcp_export is only available for a2a services")
	}
	if a := in.OutboundAuth; a != nil {
		switch a.Kind {
		case "bearer":
		case "header":
			if a.HeaderName == "" {
				return httpx.BadRequest("outbound_auth.header_name is required for kind=header")
			}
		default:
			return httpx.BadRequest("outbound_auth.kind must be bearer or header")
		}
		if a.Value == "" {
			return httpx.BadRequest("outbound_auth.value is required")
		}
	}
	return nil
}

// RegisterWithToken is the route services use to register themselves.
func (r *Registry) RegisterWithToken(ctx context.Context, in RegisterInput) (RegisterResult, error) {
	if in.RegistrationToken == "" {
		return RegisterResult{}, httpx.ErrUnauthorized
	}
	if err := in.validate(); err != nil {
		return RegisterResult{}, err
	}
	fetched, err := r.fetch(ctx, in)
	if err != nil {
		return RegisterResult{}, err
	}
	var res RegisterResult
	err = r.Store.InTx(ctx, func(q *store.Queries) error {
		tok, err := q.GetUsableRegistrationToken(ctx, auth.HashToken(in.RegistrationToken))
		if errors.Is(err, store.ErrNotFound) {
			return httpx.NewError(401, "invalid_token", "registration token is invalid, expired or already used")
		}
		if err != nil {
			return err
		}
		if !tok.Allows(in.Type) {
			return httpx.ErrForbidden
		}
		owner, err := q.GetUserByID(ctx, tok.OwnerUserID)
		if err != nil {
			return err
		}
		status := store.StatusPending
		if tok.AutoApprove {
			status = store.StatusActive
		}
		res, err = r.upsert(ctx, q, owner, in, fetched, status)
		if err != nil {
			return err
		}
		if tok.SingleUse {
			return q.MarkRegistrationTokenUsed(ctx, tok.ID)
		}
		return nil
	})
	return res, err
}

// RegisterByUser is manual registration from the panel; it starts active for admins.
func (r *Registry) RegisterByUser(ctx context.Context, user store.User, in RegisterInput) (RegisterResult, error) {
	in.RegistrationToken = ""
	if err := in.validate(); err != nil {
		return RegisterResult{}, err
	}
	fetched, err := r.fetch(ctx, in)
	if err != nil {
		return RegisterResult{}, err
	}
	status := store.StatusPending
	if user.IsAdmin() {
		status = store.StatusActive
	}
	var res RegisterResult
	err = r.Store.InTx(ctx, func(q *store.Queries) error {
		res, err = r.upsert(ctx, q, user, in, fetched, status)
		return err
	})
	return res, err
}

func (r *Registry) fetch(ctx context.Context, in RegisterInput) (Fetched, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	f, err := r.Fetcher.Fetch(ctx, in.Type, in.URL, in.DescriptorURL)
	if err != nil {
		return f, httpx.NewError(422, "invalid_descriptor", err.Error())
	}
	return f, nil
}

func (r *Registry) upsert(ctx context.Context, q *store.Queries, owner store.User, in RegisterInput, f Fetched, status string) (RegisterResult, error) {
	name := firstNonEmpty(in.Name, f.Name, in.Alias)
	desc := firstNonEmpty(in.Description, f.Description)
	res := RegisterResult{}

	svc, err := q.GetServiceByBaseURL(ctx, in.URL)
	switch {
	case err == nil:
		// Registering the same URL again updates the service, if owner and type match.
		if svc.OwnerUserID != owner.ID && !owner.IsAdmin() {
			return res, httpx.Conflict("this URL is already registered by another owner")
		}
		if svc.Type != in.Type {
			return res, httpx.Conflict("this URL is already registered with another type")
		}
		if svc.Alias != in.Alias {
			return res, httpx.Conflict(fmt.Sprintf("this URL is already registered with alias %q", svc.Alias))
		}
		if err := q.UpdateServiceRegistration(ctx, svc.ID, name, desc, in.DescriptorURL, in.HealthURL, in.MCPExport, in.Public); err != nil {
			return res, err
		}
	case errors.Is(err, store.ErrNotFound):
		svc, err = q.CreateService(ctx, store.NewService{
			Namespace: owner.Handle, Alias: in.Alias, Type: in.Type, Name: name, Description: desc,
			BaseURL: in.URL, DescriptorURL: in.DescriptorURL, OwnerUserID: owner.ID, Status: status,
			HealthURL: in.HealthURL, MCPExport: in.MCPExport != nil && *in.MCPExport,
			Public: in.Public != nil && *in.Public,
		})
		if errors.Is(err, store.ErrNameTaken) {
			return res, httpx.Conflict(fmt.Sprintf("alias %q is already in use in namespace %q", in.Alias, owner.Handle))
		}
		if err != nil {
			return res, err
		}
		res.Created = true
	default:
		return res, err
	}

	if _, err := q.SaveDescriptor(ctx, store.Descriptor{
		ServiceID: svc.ID, Kind: f.Kind, Body: f.Body, Summary: f.Summary,
		ProtocolVersion: f.ProtocolVersion, Hash: f.Hash(),
	}); err != nil {
		return res, err
	}

	if a := in.OutboundAuth; a != nil {
		kind, header := store.CredOutboundBearer, (*string)(nil)
		if a.Kind == "header" {
			kind, header = store.CredOutboundHeader, &a.HeaderName
		}
		if err := q.SetOutboundCredential(ctx, svc.ID, kind, r.Sealer.Seal(a.Value), header); err != nil {
			return res, err
		}
	}

	// Agents get an API key to consume other services. The key is issued only
	// once; to replace it, rotate it in the panel.
	if svc.Type == store.TypeA2A {
		has, err := q.HasInboundKey(ctx, store.KindService, svc.ID)
		if err != nil {
			return res, err
		}
		if !has {
			key, prefix, hash := auth.NewAPIKey()
			if err := q.ReplaceInboundKey(ctx, store.KindService, svc.ID, prefix, hash); err != nil {
				return res, err
			}
			res.APIKey = key
		}
	}

	if res.Service, err = q.GetService(ctx, svc.ID); err != nil {
		return res, err
	}
	res.Gateway = r.GatewayURL(res.Service)
	res.MCP = r.MCPURL(res.Service)
	return res, nil
}

// Refresh fetches a service's descriptor again and updates its health.
func (r *Registry) Refresh(ctx context.Context, svc store.Service) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	f, err := r.Fetcher.Fetch(ctx, svc.Type, svc.BaseURL, svc.DescriptorURL)
	if err != nil {
		_ = r.Store.SetDescriptorResult(ctx, svc.ID, false, err.Error())
		return err
	}
	return r.Store.InTx(ctx, func(q *store.Queries) error {
		if _, err := q.SaveDescriptor(ctx, store.Descriptor{
			ServiceID: svc.ID, Kind: f.Kind, Body: f.Body, Summary: f.Summary,
			ProtocolVersion: f.ProtocolVersion, Hash: f.Hash(),
		}); err != nil {
			return err
		}
		return q.SetDescriptorResult(ctx, svc.ID, true, "")
	})
}

// RunRefresher refreshes every active service on each interval.
func (r *Registry) RunRefresher(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		svcs, err := r.Store.ListServices(ctx, store.ServiceFilter{})
		if err != nil {
			r.Log.Error("refresh: listing services", "err", err)
			continue
		}
		for _, s := range svcs {
			if !s.Reachable() {
				continue
			}
			if err := r.Refresh(ctx, s); err != nil {
				r.Log.Warn("refresh failed", "service", s.Namespace+"/"+s.Alias, "err", err)
			}
		}
	}
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
