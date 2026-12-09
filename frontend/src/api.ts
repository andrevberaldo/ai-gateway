// Client for the gateway management API. The session travels in an HttpOnly cookie.

export type ServiceType = "a2a" | "mcp" | "rest";
export type ServiceStatus = "pending" | "active" | "unhealthy" | "disabled";

export interface User {
  id: string;
  email: string;
  handle: string;
  role: "admin" | "user";
  created_at: string;
}

export interface Service {
  id: string;
  namespace: string;
  alias: string;
  type: ServiceType;
  name: string;
  description: string;
  base_url: string;
  descriptor_url: string;
  owner_user_id: string;
  status: ServiceStatus;
  last_seen_at: string | null;
  last_error: string;
  created_at: string;
  health_url: string;
  health_status: "available" | "unavailable";
  health_error: string;
  health_failures: number;
  health_checked_at: string | null;
  health_changed_at: string | null;
  /** A2A only: the gateway also serves the agent as an MCP server. */
  mcp_export: boolean;
  /** Reachable from the internet through the gateway. Private (false) services only answer the private network. */
  public: boolean;
}

export interface HealthCheck {
  id: number;
  ok: boolean;
  status_code: number;
  latency_ms: number;
  error: string;
  checked_at: string;
}

export interface AvailabilityPoint {
  t: string;
  checks: number;
  failures: number;
  /** 0 to 1, or null when there was no check. */
  uptime: number | null;
  latency_ms: number;
}

export interface ServiceHealth {
  service_id: string;
  health_url: string;
  resolved_url: string;
  status: "available" | "unavailable";
  error: string;
  failures: number;
  checked_at: string | null;
  changed_at: string | null;
  range: string;
  bucket_seconds: number;
  availability: {
    checks: number;
    failures: number;
    uptime: number | null;
    latency_p50_ms: number;
    latency_p95_ms: number;
    series: AvailabilityPoint[];
  };
  recent: HealthCheck[];
}

export interface Descriptor {
  id: string;
  kind: "agent_card" | "mcp_discovery" | "openapi";
  body: unknown;
  summary: DescriptorSummary;
  protocol_version: string;
  hash: string;
  fetched_at: string;
}

export interface DescriptorSummary {
  skills?: { id: string; name: string; description: string }[];
  tools?: { name: string; description: string }[];
  operations?: { method: string; path: string; operation_id?: string; summary?: string }[];
  interfaces?: string[];
  title?: string;
}

export interface ServiceDetail {
  service: Service;
  gateway_url: string;
  /** Address of the MCP facade, when an A2A agent exports MCP; otherwise "". */
  mcp_url: string;
  descriptor: Descriptor | null;
  history: Descriptor[];
  has_outbound_auth: boolean;
  has_inbound_api_key: boolean;
}

export interface Client {
  id: string;
  namespace: string;
  alias: string;
  name: string;
  kind: "app" | "user";
  owner_user_id: string;
  status: "active" | "disabled";
  created_at: string;
}

export interface Connection {
  id: string;
  consumer_kind: "service" | "client";
  consumer_id: string;
  target_service_id: string;
  status: "active" | "inactive";
  created_at: string;
}

export interface CallLog {
  id: number;
  connection_id: string | null;
  consumer_kind: string;
  consumer_id: string;
  target_service_id: string;
  protocol: string;
  method: string;
  task_id: string;
  status_code: number;
  latency_ms: number;
  ttfb_ms: number;
  bytes_in: number;
  bytes_out: number;
  request_id: string;
  trace_id: string;
  error: string;
  created_at: string;
}

export interface RegistrationToken {
  id: string;
  description: string;
  owner_user_id: string;
  allowed_types: ServiceType[];
  auto_approve: boolean;
  single_use: boolean;
  expires_at: string | null;
  used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

export type GraphRole = "center" | "outbound" | "inbound" | "available" | "node";

export interface GraphNodeDTO {
  id: string;
  role: GraphRole;
  data: {
    kind: "service" | "client";
    entity_id: string;
    type: string;
    namespace: string;
    alias: string;
    name: string;
    status: string;
    /** Services only. */
    health?: "available" | "unavailable";
    health_error?: string;
    health_checked_at?: string;
  };
}

export interface GraphEdgeDTO {
  id: string;
  source: string;
  target: string;
  data: { connection_id?: string; status: "active" | "inactive" | "available" };
}

export interface GraphDTO {
  nodes: GraphNodeDTO[];
  edges: GraphEdgeDTO[];
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, data.code ?? "error", data.message ?? res.statusText);
  return data as T;
}

export const api = {
  get: <T>(p: string) => request<T>("GET", p),
  post: <T>(p: string, b?: unknown) => request<T>("POST", p, b ?? {}),
  patch: <T>(p: string, b: unknown) => request<T>("PATCH", p, b),
  del: (p: string) => request<void>("DELETE", p),
};

export const ref = (x: { namespace: string; alias: string }) => `${x.namespace}/${x.alias}`;
