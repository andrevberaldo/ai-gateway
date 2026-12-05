// Responses of the statistics API (GET /api/v1/stats and /api/v1/stats/live).

export type StatsRange = "15m" | "1h" | "6h" | "24h" | "7d" | "30d";
export const STATS_RANGES: StatsRange[] = ["15m", "1h", "6h", "24h", "7d", "30d"];

export interface Latency {
  p50: number;
  p95: number;
  p99: number;
  avg: number;
  max: number;
}

export interface StatsSummary {
  calls: number;
  errors: number;
  server_errors: number;
  error_rate: number;
  rps_avg: number;
  rps_peak: number;
  latency_ms: Latency;
  ttfb_p95_ms: number;
  bytes_in: number;
  bytes_out: number;
  consumers: number;
  services: number;
}

export interface StatsPoint {
  t: string;
  calls: number;
  errors: number;
  rps: number;
  latency_ms: Latency;
}

export interface GroupStats {
  calls: number;
  errors: number;
  error_rate: number;
  rps: number;
  latency_ms: Latency;
  last_call_at: string;
}

export interface ServiceStats extends GroupStats {
  service_id: string;
}

export interface ConnectionStats extends GroupStats {
  connection_id: string;
  consumer_kind: "service" | "client";
  consumer_id: string;
  target_service_id: string;
}

export interface MethodStats extends GroupStats {
  protocol: string;
  method: string;
}

export interface StatusCount {
  code: number;
  upstream_error: boolean;
  calls: number;
}

export interface StatsResponse {
  range: StatsRange;
  from: string;
  to: string;
  bucket_seconds: number;
  summary: StatsSummary;
  previous: StatsSummary;
  series: StatsPoint[];
  status_codes: StatusCount[];
  by_service: ServiceStats[];
  by_connection: ConnectionStats[];
  by_method: MethodStats[];
}

export interface LiveRate {
  rps_10s: number;
  rps_60s: number;
  peak_rps: number;
  calls_60s: number;
  errors_60s: number;
  inflight: number;
  series?: number[];
}

export interface LiveResponse {
  at: string;
  all: LiveRate;
  services: Record<string, LiveRate>;
  connections: Record<string, LiveRate>;
}

export interface StatsScope {
  serviceId?: string;
  consumerId?: string;
  connectionId?: string;
}

export function statsQuery(range: StatsRange, scope: StatsScope = {}): string {
  const p = new URLSearchParams({ range });
  if (scope.serviceId) p.set("service_id", scope.serviceId);
  if (scope.consumerId) p.set("consumer_id", scope.consumerId);
  if (scope.connectionId) p.set("connection_id", scope.connectionId);
  return `/api/v1/stats?${p}`;
}
