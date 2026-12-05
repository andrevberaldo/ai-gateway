import { describe, expect, it } from "vitest";
import type { CallLog } from "../api";
import { callStats } from "./callStats";

const call = (latency_ms: number, status_code = 200, error = ""): CallLog => ({
  id: latency_ms,
  connection_id: null,
  consumer_kind: "service",
  consumer_id: "a",
  target_service_id: "b",
  protocol: "mcp",
  method: "tools/list",
  task_id: "",
  status_code,
  latency_ms,
  ttfb_ms: latency_ms,
  bytes_in: 0,
  bytes_out: 0,
  request_id: "",
  trace_id: "",
  error,
  created_at: "2026-01-01T00:00:00Z",
});

describe("callStats", () => {
  it("is all zeros for no calls", () => {
    expect(callStats([])).toEqual({ total: 0, errors: 0, errorRate: 0, p50: 0, p95: 0 });
  });

  it("counts 4xx, 5xx and calls with an error message as failures", () => {
    const s = callStats([call(1), call(2, 404), call(3, 502), call(4, 200, "timeout")]);
    expect(s.errors).toBe(3);
    expect(s.errorRate).toBe(0.75);
  });

  it("uses nearest-rank percentiles", () => {
    const s = callStats(Array.from({ length: 20 }, (_, i) => call(i + 1)));
    expect(s.p50).toBe(10);
    expect(s.p95).toBe(19);
  });
});
