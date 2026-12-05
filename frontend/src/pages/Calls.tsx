import { useEffect, useRef, useState } from "react";
import { FormControlLabel, Switch, Tooltip } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type CallLog } from "../api";
import { CallsList } from "../components/CallsList";
import { CallStatsTiles } from "../components/CallStatsTiles";
import { ErrorText } from "../components/common";
import { FilterChips, PageHeader } from "../ui";

type ProtocolFilter = "" | "a2a" | "mcp" | "rest";

export function CallsPage() {
  const { t } = useTranslation();
  const [protocol, setProtocol] = useState<ProtocolFilter>("");
  const [live, setLive] = useState(false);
  const calls = useQuery({
    queryKey: ["calls", protocol],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?limit=200${protocol ? `&protocol=${protocol}` : ""}`),
    refetchInterval: live ? 2_000 : 5_000,
  });
  // In live mode, calls that were not in the previous fetch flash briefly.
  const seen = useRef<Set<number> | null>(null);
  const [fresh, setFresh] = useState<Set<number>>(new Set());
  useEffect(() => {
    if (!calls.data) return;
    const ids = new Set(calls.data.map((c) => c.id));
    if (seen.current && live) setFresh(new Set([...ids].filter((id) => !seen.current!.has(id))));
    seen.current = ids;
  }, [calls.data, live]);
  useEffect(() => {
    seen.current = null;
  }, [protocol]);
  return (
    <>
      <PageHeader
        title={t("calls.title")}
        subtitle={t("calls.hint")}
        actions={
          <Tooltip title={t("calls.liveHint")}>
            <FormControlLabel control={<Switch checked={live} onChange={(e) => setLive(e.target.checked)} />} label={t("calls.live")} />
          </Tooltip>
        }
      />
      <FilterChips<ProtocolFilter>
        label={t("calls.columns.protocol")}
        value={protocol}
        onChange={setProtocol}
        options={[
          { value: "", label: t("common.all") },
          { value: "a2a", label: t("types.a2a") },
          { value: "mcp", label: t("types.mcp") },
          { value: "rest", label: t("types.rest") },
        ]}
      />
      <ErrorText error={calls.error} />
      {calls.data && calls.data.length > 0 && <CallStatsTiles calls={calls.data} />}
      <CallsList calls={calls.data} loading={calls.isLoading} highlight={live ? fresh : undefined} />
    </>
  );
}
