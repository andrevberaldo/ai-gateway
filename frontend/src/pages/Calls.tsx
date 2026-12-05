import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type CallLog } from "../api";
import { CallsTable } from "../components/AgentGraph";
import { ErrorText, Section } from "../components/common";

export function CallsPage() {
  const { t } = useTranslation();
  const [protocol, setProtocol] = useState("");
  const calls = useQuery({
    queryKey: ["calls", protocol],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?limit=200${protocol ? `&protocol=${protocol}` : ""}`),
    refetchInterval: 5_000,
  });
  return (
    <Section
      title={t("calls.title")}
      actions={
        <select value={protocol} onChange={(e) => setProtocol(e.target.value)}>
          <option value="">{t("calls.allProtocols")}</option>
          <option value="a2a">{t("types.a2a")}</option>
          <option value="mcp">{t("types.mcp")}</option>
          <option value="rest">{t("types.rest")}</option>
        </select>
      }
    >
      <ErrorText error={calls.error} />
      <CallsTable calls={calls.data ?? []} />
    </Section>
  );
}
