package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const userCols = `id, email, handle, password_hash, role, created_at`
const serviceCols = `id, namespace, alias, type, name, description, base_url, descriptor_url, owner_user_id,
	status, current_descriptor_id, last_seen_at, last_error, created_at, updated_at, health_url, health_status,
	health_error, health_failures, health_checked_at, health_changed_at, mcp_export, public`
const clientCols = `id, namespace, alias, name, kind, owner_user_id, status, created_at`
const tokenCols = `id, token_hash, description, owner_user_id, allowed_types, auto_approve, single_use,
	expires_at, used_at, revoked_at, created_at`
const credCols = `id, owner_kind, owner_id, kind, key_prefix, secret_hash, secret_enc, header_name, created_at, revoked_at`
const connCols = `id, consumer_kind, consumer_id, target_service_id, status, created_by, created_at`
const descCols = `id, service_id, kind, body, summary, protocol_version, hash, fetched_at`

func one[T any](rows pgx.Rows, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[T])
	return v, notFound(err)
}

func many[T any](rows pgx.Rows, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	v, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	if v == nil {
		v = []T{}
	}
	return v, err
}

// ---------- users and sessions ----------

func (q *Queries) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := q.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (q *Queries) CreateUser(ctx context.Context, email, handle, pwHash, role string) (User, error) {
	u, err := one[User](q.db.Query(ctx, `INSERT INTO users (email, handle, password_hash, role)
		VALUES ($1, $2, $3, $4) RETURNING `+userCols, strings.ToLower(email), handle, pwHash, role))
	if uniqueViolation(err) {
		return u, ErrConflict
	}
	return u, err
}

func (q *Queries) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return one[User](q.db.Query(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, strings.ToLower(email)))
}

func (q *Queries) GetUserByID(ctx context.Context, id string) (User, error) {
	return one[User](q.db.Query(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (q *Queries) ListUsers(ctx context.Context) ([]User, error) {
	return many[User](q.db.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY created_at`))
}

func (q *Queries) CreateSession(ctx context.Context, tokenHash, userID string, expires time.Time) error {
	_, err := q.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expires)
	return err
}

func (q *Queries) GetSessionUser(ctx context.Context, tokenHash string) (User, error) {
	return one[User](q.db.Query(ctx, `SELECT u.id, u.email, u.handle, u.password_hash, u.role, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

func (q *Queries) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := q.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// ---------- registration tokens ----------

type NewRegistrationToken struct {
	TokenHash    string
	Description  string
	OwnerUserID  string
	AllowedTypes []string
	AutoApprove  bool
	SingleUse    bool
	ExpiresAt    *time.Time
}

func (q *Queries) CreateRegistrationToken(ctx context.Context, t NewRegistrationToken) (RegistrationToken, error) {
	return one[RegistrationToken](q.db.Query(ctx, `INSERT INTO registration_tokens
		(token_hash, description, owner_user_id, allowed_types, auto_approve, single_use, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+tokenCols,
		t.TokenHash, t.Description, t.OwnerUserID, t.AllowedTypes, t.AutoApprove, t.SingleUse, t.ExpiresAt))
}

func (q *Queries) ListRegistrationTokens(ctx context.Context) ([]RegistrationToken, error) {
	return many[RegistrationToken](q.db.Query(ctx, `SELECT `+tokenCols+` FROM registration_tokens ORDER BY created_at DESC`))
}

// GetUsableRegistrationToken locks the row for the rest of the transaction.
func (q *Queries) GetUsableRegistrationToken(ctx context.Context, tokenHash string) (RegistrationToken, error) {
	return one[RegistrationToken](q.db.Query(ctx, `SELECT `+tokenCols+` FROM registration_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > now())
		  AND (NOT single_use OR used_at IS NULL)
		FOR UPDATE`, tokenHash))
}

func (q *Queries) MarkRegistrationTokenUsed(ctx context.Context, id string) error {
	_, err := q.db.Exec(ctx, `UPDATE registration_tokens SET used_at = now() WHERE id = $1`, id)
	return err
}

func (q *Queries) RevokeRegistrationToken(ctx context.Context, id string) error {
	tag, err := q.db.Exec(ctx, `UPDATE registration_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- names (namespace + alias) ----------

func (q *Queries) ReserveName(ctx context.Context, ns, alias, ownerKind, ownerID string) error {
	_, err := q.db.Exec(ctx, `INSERT INTO names (namespace, alias, owner_kind, owner_id) VALUES ($1, $2, $3, $4)`,
		ns, alias, ownerKind, ownerID)
	if uniqueViolation(err) {
		return ErrNameTaken
	}
	return err
}

func (q *Queries) RenameName(ctx context.Context, ns, oldAlias, newAlias string) error {
	_, err := q.db.Exec(ctx, `UPDATE names SET alias = $3 WHERE namespace = $1 AND alias = $2`, ns, oldAlias, newAlias)
	if uniqueViolation(err) {
		return ErrNameTaken
	}
	return err
}

func (q *Queries) ReleaseName(ctx context.Context, ns, alias string) error {
	_, err := q.db.Exec(ctx, `DELETE FROM names WHERE namespace = $1 AND alias = $2`, ns, alias)
	return err
}

// ---------- services ----------

type NewService struct {
	Namespace, Alias string
	Type             ServiceType
	Name             string
	Description      string
	BaseURL          string
	DescriptorURL    string
	OwnerUserID      string
	Status           string
	HealthURL        string
	MCPExport        bool
	Public           bool
}

func (q *Queries) CreateService(ctx context.Context, s NewService) (Service, error) {
	id := NewID()
	if err := q.ReserveName(ctx, s.Namespace, s.Alias, KindService, id); err != nil {
		return Service{}, err
	}
	svc, err := one[Service](q.db.Query(ctx, `INSERT INTO services
		(id, namespace, alias, type, name, description, base_url, descriptor_url, owner_user_id, status, last_seen_at, health_url, mcp_export, public)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), $11, $12, $13) RETURNING `+serviceCols,
		id, s.Namespace, s.Alias, s.Type, s.Name, s.Description, s.BaseURL, s.DescriptorURL, s.OwnerUserID, s.Status, s.HealthURL,
		s.MCPExport, s.Public))
	if uniqueViolation(err) {
		return svc, ErrConflict
	}
	return svc, err
}

func (q *Queries) GetService(ctx context.Context, id string) (Service, error) {
	return one[Service](q.db.Query(ctx, `SELECT `+serviceCols+` FROM services WHERE id = $1`, id))
}

func (q *Queries) GetServiceByBaseURL(ctx context.Context, url string) (Service, error) {
	return one[Service](q.db.Query(ctx, `SELECT `+serviceCols+` FROM services WHERE base_url = $1 FOR UPDATE`, url))
}

func (q *Queries) GetServiceByName(ctx context.Context, ns, alias string) (Service, error) {
	return one[Service](q.db.Query(ctx, `SELECT `+serviceCols+` FROM services WHERE namespace = $1 AND alias = $2`, ns, alias))
}

type ServiceFilter struct {
	Type      string
	Status    string
	Namespace string
}

func (q *Queries) ListServices(ctx context.Context, f ServiceFilter) ([]Service, error) {
	return many[Service](q.db.Query(ctx, `SELECT `+serviceCols+` FROM services
		WHERE ($1 = '' OR type = $1) AND ($2 = '' OR status = $2) AND ($3 = '' OR namespace = $3)
		ORDER BY namespace, alias`, f.Type, f.Status, f.Namespace))
}

// UpdateServiceRegistration updates a service that registered again.
// An empty healthURL keeps the one already configured, and so does a nil mcpExport or public.
func (q *Queries) UpdateServiceRegistration(ctx context.Context, id, name, description, descriptorURL, healthURL string,
	mcpExport, public *bool) error {
	_, err := q.db.Exec(ctx, `UPDATE services SET name = $2, description = $3, descriptor_url = $4,
		last_seen_at = now(), last_error = '', updated_at = now(),
		health_url = CASE WHEN $5 = '' THEN health_url ELSE $5 END,
		mcp_export = coalesce($6, mcp_export),
		public = coalesce($7, public)
		WHERE id = $1`, id, name, description, descriptorURL, healthURL, mcpExport, public)
	return err
}

type ServicePatch struct {
	Name      *string
	Alias     *string
	Status    *string
	HealthURL *string
	MCPExport *bool
	Public    *bool
}

func (q *Queries) PatchService(ctx context.Context, svc Service, p ServicePatch) (Service, error) {
	if p.Alias != nil && *p.Alias != svc.Alias {
		if err := q.RenameName(ctx, svc.Namespace, svc.Alias, *p.Alias); err != nil {
			return svc, err
		}
		svc.Alias = *p.Alias
	}
	if p.Name != nil {
		svc.Name = *p.Name
	}
	if p.Status != nil {
		svc.Status = *p.Status
	}
	if p.HealthURL != nil {
		svc.HealthURL = *p.HealthURL
	}
	if p.MCPExport != nil {
		svc.MCPExport = *p.MCPExport
	}
	if p.Public != nil {
		svc.Public = *p.Public
	}
	return one[Service](q.db.Query(ctx, `UPDATE services SET alias = $2, name = $3, status = $4, health_url = $5,
		mcp_export = $6, public = $7, updated_at = now() WHERE id = $1 RETURNING `+serviceCols,
		svc.ID, svc.Alias, svc.Name, svc.Status, svc.HealthURL, svc.MCPExport, svc.Public))
}

func (q *Queries) DeleteService(ctx context.Context, svc Service) error {
	if _, err := q.db.Exec(ctx, `DELETE FROM connections WHERE consumer_kind = 'service' AND consumer_id = $1`, svc.ID); err != nil {
		return err
	}
	if _, err := q.db.Exec(ctx, `DELETE FROM credentials WHERE owner_kind = 'service' AND owner_id = $1`, svc.ID); err != nil {
		return err
	}
	if _, err := q.db.Exec(ctx, `DELETE FROM services WHERE id = $1`, svc.ID); err != nil {
		return err
	}
	return q.ReleaseName(ctx, svc.Namespace, svc.Alias)
}

// SetDescriptorResult records the result of the periodic descriptor refresh.
// Availability is up to the health checks.
func (q *Queries) SetDescriptorResult(ctx context.Context, id string, ok bool, errMsg string) error {
	if ok {
		_, err := q.db.Exec(ctx, `UPDATE services SET last_seen_at = now(), last_error = '' WHERE id = $1`, id)
		return err
	}
	_, err := q.db.Exec(ctx, `UPDATE services SET last_error = $2 WHERE id = $1`, id, errMsg)
	return err
}

// ---------- descriptors ----------

// SaveDescriptor stores a new version if the hash changed and marks it current.
func (q *Queries) SaveDescriptor(ctx context.Context, d Descriptor) (changed bool, err error) {
	var current string
	err = q.db.QueryRow(ctx, `SELECT d.hash FROM services s JOIN service_descriptors d ON d.id = s.current_descriptor_id
		WHERE s.id = $1`, d.ServiceID).Scan(&current)
	if err != nil && notFound(err) != ErrNotFound {
		return false, err
	}
	if current == d.Hash {
		return false, nil
	}
	var id string
	err = q.db.QueryRow(ctx, `INSERT INTO service_descriptors (service_id, kind, body, summary, protocol_version, hash)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		d.ServiceID, d.Kind, d.Body, d.Summary, d.ProtocolVersion, d.Hash).Scan(&id)
	if err != nil {
		return false, err
	}
	_, err = q.db.Exec(ctx, `UPDATE services SET current_descriptor_id = $2, updated_at = now() WHERE id = $1`, d.ServiceID, id)
	return true, err
}

func (q *Queries) GetCurrentDescriptor(ctx context.Context, serviceID string) (Descriptor, error) {
	return one[Descriptor](q.db.Query(ctx, `SELECT d.id, d.service_id, d.kind, d.body, d.summary, d.protocol_version, d.hash, d.fetched_at
		FROM services s JOIN service_descriptors d ON d.id = s.current_descriptor_id WHERE s.id = $1`, serviceID))
}

func (q *Queries) ListDescriptors(ctx context.Context, serviceID string) ([]Descriptor, error) {
	return many[Descriptor](q.db.Query(ctx, `SELECT `+descCols+` FROM service_descriptors
		WHERE service_id = $1 ORDER BY fetched_at DESC LIMIT 20`, serviceID))
}

// ---------- external clients ----------

func (q *Queries) CreateClient(ctx context.Context, ns, alias, name, kind, ownerID string) (Client, error) {
	id := NewID()
	if err := q.ReserveName(ctx, ns, alias, KindClient, id); err != nil {
		return Client{}, err
	}
	return one[Client](q.db.Query(ctx, `INSERT INTO clients (id, namespace, alias, name, kind, owner_user_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+clientCols, id, ns, alias, name, kind, ownerID))
}

func (q *Queries) GetClient(ctx context.Context, id string) (Client, error) {
	return one[Client](q.db.Query(ctx, `SELECT `+clientCols+` FROM clients WHERE id = $1`, id))
}

func (q *Queries) ListClients(ctx context.Context) ([]Client, error) {
	return many[Client](q.db.Query(ctx, `SELECT `+clientCols+` FROM clients ORDER BY namespace, alias`))
}

func (q *Queries) PatchClient(ctx context.Context, c Client, name, status *string) (Client, error) {
	if name != nil {
		c.Name = *name
	}
	if status != nil {
		c.Status = *status
	}
	return one[Client](q.db.Query(ctx, `UPDATE clients SET name = $2, status = $3 WHERE id = $1 RETURNING `+clientCols,
		c.ID, c.Name, c.Status))
}

func (q *Queries) DeleteClient(ctx context.Context, c Client) error {
	for _, stmt := range []string{
		`DELETE FROM connections WHERE consumer_kind = 'client' AND consumer_id = $1`,
		`DELETE FROM credentials WHERE owner_kind = 'client' AND owner_id = $1`,
		`DELETE FROM clients WHERE id = $1`,
	} {
		if _, err := q.db.Exec(ctx, stmt, c.ID); err != nil {
			return err
		}
	}
	return q.ReleaseName(ctx, c.Namespace, c.Alias)
}

// ---------- credentials ----------

// ReplaceInboundKey revokes the owner's previous key and stores the new one.
func (q *Queries) ReplaceInboundKey(ctx context.Context, ownerKind, ownerID, prefix, hash string) error {
	if _, err := q.db.Exec(ctx, `UPDATE credentials SET revoked_at = now()
		WHERE owner_kind = $1 AND owner_id = $2 AND kind = 'inbound_api_key' AND revoked_at IS NULL`, ownerKind, ownerID); err != nil {
		return err
	}
	_, err := q.db.Exec(ctx, `INSERT INTO credentials (owner_kind, owner_id, kind, key_prefix, secret_hash)
		VALUES ($1, $2, 'inbound_api_key', $3, $4)`, ownerKind, ownerID, prefix, hash)
	return err
}

func (q *Queries) HasInboundKey(ctx context.Context, ownerKind, ownerID string) (bool, error) {
	var ok bool
	err := q.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM credentials WHERE owner_kind = $1 AND owner_id = $2
		AND kind = 'inbound_api_key' AND revoked_at IS NULL)`, ownerKind, ownerID).Scan(&ok)
	return ok, err
}

func (q *Queries) GetInboundKeyByPrefix(ctx context.Context, prefix string) (Credential, error) {
	return one[Credential](q.db.Query(ctx, `SELECT `+credCols+` FROM credentials
		WHERE key_prefix = $1 AND kind = 'inbound_api_key' AND revoked_at IS NULL`, prefix))
}

// SetOutboundCredential replaces the credential the gateway uses to call the service.
func (q *Queries) SetOutboundCredential(ctx context.Context, serviceID, kind string, enc []byte, header *string) error {
	if _, err := q.db.Exec(ctx, `UPDATE credentials SET revoked_at = now() WHERE owner_kind = 'service' AND owner_id = $1
		AND kind IN ('outbound_bearer', 'outbound_header') AND revoked_at IS NULL`, serviceID); err != nil {
		return err
	}
	if kind == "" {
		return nil // remove only
	}
	_, err := q.db.Exec(ctx, `INSERT INTO credentials (owner_kind, owner_id, kind, secret_enc, header_name)
		VALUES ('service', $1, $2, $3, $4)`, serviceID, kind, enc, header)
	return err
}

func (q *Queries) GetOutboundCredential(ctx context.Context, serviceID string) (Credential, error) {
	return one[Credential](q.db.Query(ctx, `SELECT `+credCols+` FROM credentials WHERE owner_kind = 'service'
		AND owner_id = $1 AND kind IN ('outbound_bearer', 'outbound_header') AND revoked_at IS NULL`, serviceID))
}

// ResolveConsumer finds the agent or client that owns a credential.
func (q *Queries) ResolveConsumer(ctx context.Context, ownerKind, ownerID string) (Consumer, string, error) {
	c := Consumer{Kind: ownerKind, ID: ownerID}
	var status, typ string
	var err error
	switch ownerKind {
	case KindService:
		err = q.db.QueryRow(ctx, `SELECT namespace, alias, status, type FROM services WHERE id = $1`, ownerID).
			Scan(&c.Namespace, &c.Alias, &status, &typ)
		if err == nil && typ != string(TypeA2A) {
			return c, "", fmt.Errorf("only A2A agents consume services")
		}
	case KindClient:
		err = q.db.QueryRow(ctx, `SELECT namespace, alias, status FROM clients WHERE id = $1`, ownerID).
			Scan(&c.Namespace, &c.Alias, &status)
	default:
		return c, "", fmt.Errorf("unknown consumer kind")
	}
	return c, status, notFound(err)
}

// ---------- connections ----------

func (q *Queries) CreateConnection(ctx context.Context, kind, consumerID, targetID, createdBy string) (Connection, error) {
	c, err := one[Connection](q.db.Query(ctx, `INSERT INTO connections (consumer_kind, consumer_id, target_service_id, created_by)
		VALUES ($1, $2, $3, $4) RETURNING `+connCols, kind, consumerID, targetID, createdBy))
	if uniqueViolation(err) {
		return c, ErrConflict
	}
	return c, err
}

func (q *Queries) GetConnection(ctx context.Context, id string) (Connection, error) {
	return one[Connection](q.db.Query(ctx, `SELECT `+connCols+` FROM connections WHERE id = $1`, id))
}

type ConnectionFilter struct {
	ConsumerKind string
	ConsumerID   string
	TargetID     string
}

func (q *Queries) ListConnections(ctx context.Context, f ConnectionFilter) ([]Connection, error) {
	return many[Connection](q.db.Query(ctx, `SELECT `+connCols+` FROM connections
		WHERE ($1 = '' OR consumer_kind = $1) AND ($2 = '' OR consumer_id::text = $2) AND ($3 = '' OR target_service_id::text = $3)
		ORDER BY created_at`, f.ConsumerKind, f.ConsumerID, f.TargetID))
}

func (q *Queries) SetConnectionStatus(ctx context.Context, id, status string) (Connection, error) {
	return one[Connection](q.db.Query(ctx, `UPDATE connections SET status = $2 WHERE id = $1 RETURNING `+connCols, id, status))
}

func (q *Queries) DeleteConnection(ctx context.Context, id string) error {
	tag, err := q.db.Exec(ctx, `DELETE FROM connections WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// FindActiveConnection is queried by the proxy on every call.
func (q *Queries) FindActiveConnection(ctx context.Context, kind, consumerID, targetID string) (string, error) {
	var id string
	err := q.db.QueryRow(ctx, `SELECT id FROM connections WHERE consumer_kind = $1 AND consumer_id = $2
		AND target_service_id = $3 AND status = 'active'`, kind, consumerID, targetID).Scan(&id)
	return id, notFound(err)
}

// ListReachable returns the services a consumer can call (discovery).
func (q *Queries) ListReachable(ctx context.Context, kind, consumerID, typ string) ([]ReachableService, error) {
	return many[ReachableService](q.db.Query(ctx, `SELECT s.id, s.namespace, s.alias, s.type, s.name, s.description,
			s.base_url, s.descriptor_url, s.owner_user_id, s.status, s.current_descriptor_id, s.last_seen_at,
			s.last_error, s.created_at, s.updated_at, s.health_url, s.health_status, s.health_error, s.health_failures,
			s.health_checked_at, s.health_changed_at, s.mcp_export, s.public, c.id AS connection_id, coalesce(d.summary, '{}'::jsonb) AS summary
		FROM connections c
		JOIN services s ON s.id = c.target_service_id
		LEFT JOIN service_descriptors d ON d.id = s.current_descriptor_id
		WHERE c.consumer_kind = $1 AND c.consumer_id = $2 AND c.status = 'active'
		  AND s.status IN ('active', 'unhealthy') AND ($3 = '' OR s.type = $3)
		ORDER BY s.namespace, s.alias`, kind, consumerID, typ))
}

// ---------- call log ----------

func (q *Queries) InsertCall(ctx context.Context, c CallLog) error {
	_, err := q.db.Exec(ctx, `INSERT INTO call_log (connection_id, consumer_kind, consumer_id, target_service_id,
		protocol, method, task_id, status_code, latency_ms, ttfb_ms, bytes_in, bytes_out, request_id, trace_id, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		c.ConnectionID, c.ConsumerKind, c.ConsumerID, c.TargetServiceID, c.Protocol, c.Method, c.TaskID,
		c.StatusCode, c.LatencyMS, c.TTFBMS, c.BytesIn, c.BytesOut, c.RequestID, c.TraceID, c.Error)
	return err
}

type CallFilter struct {
	ServiceID    string // as target or consumer
	ConnectionID string
	Protocol     string
	TraceID      string // matches the trace id or the request id
	FailedOnly   bool
	Limit        int
}

func (q *Queries) ListCalls(ctx context.Context, f CallFilter) ([]CallLog, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	return many[CallLog](q.db.Query(ctx, `SELECT id, connection_id, consumer_kind, consumer_id, target_service_id,
		protocol, method, task_id, status_code, latency_ms, ttfb_ms, bytes_in, bytes_out, request_id, trace_id,
		error, created_at FROM call_log
		WHERE ($1 = '' OR target_service_id::text = $1 OR consumer_id::text = $1)
		  AND ($2 = '' OR connection_id::text = $2) AND ($3 = '' OR protocol = $3)
		  AND ($5 = '' OR trace_id = $5 OR request_id = $5)
		  AND ($6 = false OR status_code >= 400 OR error <> '')
		ORDER BY created_at DESC LIMIT $4`, f.ServiceID, f.ConnectionID, f.Protocol, f.Limit, f.TraceID, f.FailedOnly))
}

// MustJSON is used when building descriptor summaries.
func MustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
