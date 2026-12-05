import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type CallLog } from "../api";
import { CallsTable } from "../components/AgentGraph";
import { ErrorText, Section } from "../components/common";

export function CallsPage() {
  const [protocol, setProtocol] = useState("");
  const calls = useQuery({
    queryKey: ["calls", protocol],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?limit=200${protocol ? `&protocol=${protocol}` : ""}`),
    refetchInterval: 5_000,
  });
  return (
    <Section
      title="Chamadas"
      actions={
        <select value={protocol} onChange={(e) => setProtocol(e.target.value)}>
          <option value="">Todos os protocolos</option>
          <option value="a2a">A2A</option>
          <option value="mcp">MCP</option>
          <option value="rest">REST</option>
        </select>
      }
    >
      <ErrorText error={calls.error} />
      <CallsTable calls={calls.data ?? []} />
    </Section>
  );
}
