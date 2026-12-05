import { useState } from "react";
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
  const calls = useQuery({
    queryKey: ["calls", protocol],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?limit=200${protocol ? `&protocol=${protocol}` : ""}`),
    refetchInterval: 5_000,
  });
  return (
    <>
      <PageHeader title={t("calls.title")} subtitle={t("calls.hint")} />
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
      <CallsList calls={calls.data} loading={calls.isLoading} />
    </>
  );
}
