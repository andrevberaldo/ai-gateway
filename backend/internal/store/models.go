package store

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"
)

type ServiceType string

const (
	TypeA2A  ServiceType = "a2a"
	TypeMCP  ServiceType = "mcp"
	TypeREST ServiceType = "rest"
)

func (t ServiceType) Valid() bool { return t == TypeA2A || t == TypeMCP || t == TypeREST }

// Service statuses.
const (
	StatusPending   = "pending"
	StatusActive    = "active"
	StatusUnhealthy = "unhealthy"
	StatusDisabled  = "disabled"
)

// Owner kinds for names, credentials and connections.
const (
	KindService = "service"
	KindClient  = "client"
)

// Credential kinds.
const (
	CredInboundAPIKey  = "inbound_api_key"
	CredOutboundBearer = "outbound_bearer"
	CredOutboundHeader = "outbound_header"
)

type User struct {
	ID           string    `db:"id" json:"id"`
	Email        string    `db:"email" json:"email"`
	Handle       string    `db:"handle" json:"handle"`
	PasswordHash string    `db:"password_hash" json:"-"`
	Role         string    `db:"role" json:"role"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}

func (u *User) IsAdmin() bool { return u.Role == "admin" }

type RegistrationToken struct {
	ID           string     `db:"id" json:"id"`
	TokenHash    string     `db:"token_hash" json:"-"`
	Description  string     `db:"description" json:"description"`
	OwnerUserID  string     `db:"owner_user_id" json:"owner_user_id"`
	AllowedTypes []string   `db:"allowed_types" json:"allowed_types"`
	AutoApprove  bool       `db:"auto_approve" json:"auto_approve"`
	SingleUse    bool       `db:"single_use" json:"single_use"`
	ExpiresAt    *time.Time `db:"expires_at" json:"expires_at"`
	UsedAt       *time.Time `db:"used_at" json:"used_at"`
	RevokedAt    *time.Time `db:"revoked_at" json:"revoked_at"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
}

func (t *RegistrationToken) Allows(st ServiceType) bool {
	for _, a := range t.AllowedTypes {
		if a == string(st) {
			return true
		}
	}
	return false
}

type Service struct {
	ID                  string      `db:"id" json:"id"`
	Namespace           string      `db:"namespace" json:"namespace"`
	Alias               string      `db:"alias" json:"alias"`
	Type                ServiceType `db:"type" json:"type"`
	Name                string      `db:"name" json:"name"`
	Description         string      `db:"description" json:"description"`
	BaseURL             string      `db:"base_url" json:"base_url"`
	DescriptorURL       string      `db:"descriptor_url" json:"descriptor_url"`
	OwnerUserID         string      `db:"owner_user_id" json:"owner_user_id"`
	Status              string      `db:"status" json:"status"`
	CurrentDescriptorID *string     `db:"current_descriptor_id" json:"current_descriptor_id"`
	LastSeenAt          *time.Time  `db:"last_seen_at" json:"last_seen_at"`
	LastError           string      `db:"last_error" json:"last_error"`
	CreatedAt           time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time   `db:"updated_at" json:"updated_at"`

	// Health: HealthURL is checked periodically; only an available service receives calls.
	HealthURL       string     `db:"health_url" json:"health_url"`
	HealthStatus    string     `db:"health_status" json:"health_status"` // available | unavailable
	HealthError     string     `db:"health_error" json:"health_error"`
	HealthFailures  int        `db:"health_failures" json:"health_failures"`
	HealthCheckedAt *time.Time `db:"health_checked_at" json:"health_checked_at"`
	HealthChangedAt *time.Time `db:"health_changed_at" json:"health_changed_at"`

	// MCPExport publishes an A2A agent as an MCP server too, at /s/{ns}/{alias}/mcp.
	MCPExport bool `db:"mcp_export" json:"mcp_export"`

	// Public services take traffic from the internet. Private ones (the default)
	// only answer callers on the private network; see proxy.FromInternet.
	Public bool `db:"public" json:"public"`
}

const (
	HealthAvailable   = "available"
	HealthUnavailable = "unavailable"
)

// Available reports whether the last health checks passed.
func (s *Service) Available() bool { return s.HealthStatus == HealthAvailable }

// ExportsMCP reports whether the gateway serves an MCP facade for this A2A agent.
func (s *Service) ExportsMCP() bool { return s.Type == TypeA2A && s.MCPExport }

// Reachable reports whether the service accepts traffic through the proxy
// (lifecycle only; the proxy also requires Available).
func (s *Service) Reachable() bool {
	return s.Status == StatusActive || s.Status == StatusUnhealthy
}

type Descriptor struct {
	ID              string          `db:"id" json:"id"`
	ServiceID       string          `db:"service_id" json:"service_id"`
	Kind            string          `db:"kind" json:"kind"`
	Body            json.RawMessage `db:"body" json:"body"`
	Summary         json.RawMessage `db:"summary" json:"summary"`
	ProtocolVersion string          `db:"protocol_version" json:"protocol_version"`
	Hash            string          `db:"hash" json:"hash"`
	FetchedAt       time.Time       `db:"fetched_at" json:"fetched_at"`
}

type Client struct {
	ID          string    `db:"id" json:"id"`
	Namespace   string    `db:"namespace" json:"namespace"`
	Alias       string    `db:"alias" json:"alias"`
	Name        string    `db:"name" json:"name"`
	Kind        string    `db:"kind" json:"kind"`
	OwnerUserID string    `db:"owner_user_id" json:"owner_user_id"`
	Status      string    `db:"status" json:"status"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
}

type Credential struct {
	ID         string     `db:"id"`
	OwnerKind  string     `db:"owner_kind"`
	OwnerID    string     `db:"owner_id"`
	Kind       string     `db:"kind"`
	KeyPrefix  *string    `db:"key_prefix"`
	SecretHash *string    `db:"secret_hash"`
	SecretEnc  []byte     `db:"secret_enc"`
	HeaderName *string    `db:"header_name"`
	CreatedAt  time.Time  `db:"created_at"`
	RevokedAt  *time.Time `db:"revoked_at"`
}

type Connection struct {
	ID              string    `db:"id" json:"id"`
	ConsumerKind    string    `db:"consumer_kind" json:"consumer_kind"`
	ConsumerID      string    `db:"consumer_id" json:"consumer_id"`
	TargetServiceID string    `db:"target_service_id" json:"target_service_id"`
	Status          string    `db:"status" json:"status"`
	CreatedBy       *string   `db:"created_by" json:"created_by"`
	CreatedAt       time.Time `db:"created_at" json:"created_at"`
}

type CallLog struct {
	ID              int64     `db:"id" json:"id"`
	ConnectionID    *string   `db:"connection_id" json:"connection_id"`
	ConsumerKind    string    `db:"consumer_kind" json:"consumer_kind"`
	ConsumerID      string    `db:"consumer_id" json:"consumer_id"`
	TargetServiceID string    `db:"target_service_id" json:"target_service_id"`
	Protocol        string    `db:"protocol" json:"protocol"`
	Method          string    `db:"method" json:"method"`
	TaskID          string    `db:"task_id" json:"task_id"`
	StatusCode      int       `db:"status_code" json:"status_code"`
	LatencyMS       int       `db:"latency_ms" json:"latency_ms"`
	TTFBMS          int       `db:"ttfb_ms" json:"ttfb_ms"`
	BytesIn         int64     `db:"bytes_in" json:"bytes_in"`
	BytesOut        int64     `db:"bytes_out" json:"bytes_out"`
	RequestID       string    `db:"request_id" json:"request_id"`
	TraceID         string    `db:"trace_id" json:"trace_id"`
	Error           string    `db:"error" json:"error"`
	CreatedAt       time.Time `db:"created_at" json:"created_at"`
}

// HealthCheck is one health check result.
type HealthCheck struct {
	ID         int64     `db:"id" json:"id"`
	ServiceID  string    `db:"service_id" json:"service_id"`
	OK         bool      `db:"ok" json:"ok"`
	StatusCode int       `db:"status_code" json:"status_code"`
	LatencyMS  int       `db:"latency_ms" json:"latency_ms"`
	Error      string    `db:"error" json:"error"`
	CheckedAt  time.Time `db:"checked_at" json:"checked_at"`
}

// Consumer identifies who calls the gateway: an agent (a2a service) or an external client.
type Consumer struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Namespace string `json:"namespace"`
	Alias     string `json:"alias"`
}

func (c Consumer) Ref() string { return c.Namespace + "/" + c.Alias }

// ReachableService is a discovery item.
type ReachableService struct {
	Service
	ConnectionID string          `db:"connection_id" json:"connection_id"`
	Summary      json.RawMessage `db:"summary" json:"summary"`
}

// NewID generates a UUID v4.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
