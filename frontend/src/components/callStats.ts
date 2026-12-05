import type { CallLog } from "../api";

export interface CallStats {
  total: number;
  errors: number;
  /** 0 to 1. */
  errorRate: number;
  p50: number;
  p95: number;
}

export const isFailed = (c: CallLog) => c.status_code >= 400 || c.error !== "";

function percentile(sorted: number[], p: number): number {
  if (!sorted.length) return 0;
  const i = Math.min(sorted.length - 1, Math.ceil((p / 100) * sorted.length) - 1);
  return sorted[Math.max(0, i)];
}

/** Summary of a list of calls: count, failures and latency percentiles (nearest rank). */
export function callStats(calls: CallLog[]): CallStats {
  const latencies = calls.map((c) => c.latency_ms).sort((a, b) => a - b);
  const errors = calls.filter(isFailed).length;
  return {
    total: calls.length,
    errors,
    errorRate: calls.length ? errors / calls.length : 0,
    p50: percentile(latencies, 50),
    p95: percentile(latencies, 95),
  };
}
