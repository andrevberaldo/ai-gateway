// Package registry cuida do registro de serviços (A2A, MCP e REST), da
// validação dos descritores e do refresh periódico.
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

// ValidAlias segue ^[a-z0-9-]{3,40}$, sem hífen nas pontas.
func ValidAlias(a string) bool { return aliasRe.MatchString(a) }

// OutboundAuth é a credencial que o gateway usa para chamar o serviço.
type OutboundAuth struct {
	Kind       string `json:"kind"` // "bearer" ou "header"
	HeaderName string `json:"header_name,omitempty"`
	Value      string `json:"value"`
}

type RegisterInput struct {
	Type              store.ServiceType `json:"type"`
	Alias             string            `json:"alias"`
	URL               string            `json:"url"`
	DescriptorURL     string            `json:"descriptor_url,omitempty"`
	Name              string            `json:"name,omitempty"`
	Description       string            `json:"description,omitempty"`
	RegistrationToken string            `json:"registration_token,omitempty"`
	OutboundAuth      *OutboundAuth     `json:"outbound_auth,omitempty"`
}

type RegisterResult struct {
	Service store.Service `json:"service"`
	Created bool          `json:"created"`
	// APIKey só aparece quando uma key nova foi emitida (agentes A2A).
	APIKey string `json:"api_key,omitempty"`
	// Gateway é o endereço do serviço através do gateway.
	Gateway string `json:"gateway_url"`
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

func normalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", httpx.BadRequest("url precisa ser http(s) absoluta")
	}
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func (in *RegisterInput) validate() error {
	if !in.Type.Valid() {
		return httpx.BadRequest("type precisa ser a2a, mcp ou rest")
	}
	if !ValidAlias(in.Alias) {
		return httpx.BadRequest("alias inválido: use 3 a 40 caracteres a-z, 0-9 e hífen")
	}
	var err error
	if in.URL, err = normalizeURL(in.URL); err != nil {
		return err
	}
	if in.Type == store.TypeREST {
		if in.DescriptorURL == "" {
			return httpx.BadRequest("descriptor_url (OpenAPI) é obrigatório para REST")
		}
		if in.DescriptorURL, err = normalizeURL(in.DescriptorURL); err != nil {
			return httpx.BadRequest("descriptor_url precisa ser http(s) absoluta")
		}
	} else {
		in.DescriptorURL = ""
	}
	if a := in.OutboundAuth; a != nil {
		switch a.Kind {
		case "bearer":
		case "header":
			if a.HeaderName == "" {
				return httpx.BadRequest("outbound_auth.header_name é obrigatório para kind=header")
			}
		default:
			return httpx.BadRequest("outbound_auth.kind precisa ser bearer ou header")
		}
		if a.Value == "" {
			return httpx.BadRequest("outbound_auth.value é obrigatório")
		}
	}
	return nil
}

// RegisterWithToken é a rota usada pelos próprios serviços.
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
			return httpx.NewError(401, "invalid_token", "token de registro inválido, expirado ou já usado")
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

// RegisterByUser é o cadastro manual pelo painel; entra ativo se for admin.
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
		// Registrar de novo a mesma URL atualiza o serviço, se for do mesmo dono e do mesmo tipo.
		if svc.OwnerUserID != owner.ID && !owner.IsAdmin() {
			return res, httpx.Conflict("essa URL já está registrada por outro dono")
		}
		if svc.Type != in.Type {
			return res, httpx.Conflict("essa URL já está registrada com outro tipo")
		}
		if svc.Alias != in.Alias {
			return res, httpx.Conflict(fmt.Sprintf("essa URL já está registrada com o alias %q", svc.Alias))
		}
		if err := q.UpdateServiceRegistration(ctx, svc.ID, name, desc, in.DescriptorURL); err != nil {
			return res, err
		}
	case errors.Is(err, store.ErrNotFound):
		svc, err = q.CreateService(ctx, store.NewService{
			Namespace: owner.Handle, Alias: in.Alias, Type: in.Type, Name: name, Description: desc,
			BaseURL: in.URL, DescriptorURL: in.DescriptorURL, OwnerUserID: owner.ID, Status: status,
		})
		if errors.Is(err, store.ErrNameTaken) {
			return res, httpx.Conflict(fmt.Sprintf("o alias %q já está em uso no namespace %q", in.Alias, owner.Handle))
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

	// Agentes recebem uma API key para consumir outros serviços. A key só é
	// emitida uma vez; para trocar, use a rotação no painel.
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
	return res, nil
}

// Refresh busca de novo o descritor de um serviço e atualiza sua saúde.
func (r *Registry) Refresh(ctx context.Context, svc store.Service) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	f, err := r.Fetcher.Fetch(ctx, svc.Type, svc.BaseURL, svc.DescriptorURL)
	if err != nil {
		_ = r.Store.SetServiceHealth(ctx, svc.ID, false, err.Error())
		return err
	}
	return r.Store.InTx(ctx, func(q *store.Queries) error {
		if _, err := q.SaveDescriptor(ctx, store.Descriptor{
			ServiceID: svc.ID, Kind: f.Kind, Body: f.Body, Summary: f.Summary,
			ProtocolVersion: f.ProtocolVersion, Hash: f.Hash(),
		}); err != nil {
			return err
		}
		return q.SetServiceHealth(ctx, svc.ID, true, "")
	})
}

// RunRefresher roda o refresh de todos os serviços ativos a cada intervalo.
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
			r.Log.Error("refresh: listando serviços", "err", err)
			continue
		}
		for _, s := range svcs {
			if !s.Reachable() {
				continue
			}
			if err := r.Refresh(ctx, s); err != nil {
				r.Log.Warn("refresh falhou", "service", s.Namespace+"/"+s.Alias, "err", err)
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
