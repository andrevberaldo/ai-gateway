import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import type { LiveResponse } from "./types";

/** Live traffic of the last minute, polled every 2 seconds while `enabled`. */
export function useLive(enabled = true) {
  return useQuery({
    queryKey: ["stats-live"],
    queryFn: () => api.get<LiveResponse>("/api/v1/stats/live"),
    refetchInterval: enabled ? 2_000 : false,
    enabled,
  });
}
