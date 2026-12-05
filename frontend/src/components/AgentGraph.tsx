import { useState } from "react";
import { Background, Controls, ReactFlow, type Edge } from "@xyflow/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, useColorScheme } from "@mui/material";
import { useDialogs } from "../ui";
import { api, type CallLog, type GraphDTO, type GraphEdgeDTO, type ServiceType } from "../api";
import { formatDateTime } from "../i18n/format";
import { agentLayout } from "../layout";
import { ErrorText } from "./common";
import { nodeTypes, toFlowEdges, toFlowNodes } from "./graph";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

/**
 * Agent view: solid arrows are enabled connections, dashed ones are available
 * services (or inactive connections). Clicking a dashed one enables it.
 */
export function AgentGraph({ serviceId }: { serviceId: string }) {
  const { t } = useTranslation();
  const { colorScheme } = useColorScheme();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const [types, setTypes] = useState<Set<string>>(new Set(TYPES));
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<GraphEdgeDTO["data"] | null>(null);

  const graph = useQuery({
    queryKey: ["graph", serviceId],
    queryFn: () => api.get<GraphDTO>(`/api/v1/services/${serviceId}/graph`),
  });

  const enable = useMutation({
    mutationFn: async (e: Edge<GraphEdgeDTO["data"]>) => {
      if (e.data?.status === "inactive" && e.data.connection_id) {
        return api.patch(`/api/v1/connections/${e.data.connection_id}`, { status: "active" });
      }
      const [, targetId] = e.target.split(":");
      return api.post("/api/v1/connections", {
        consumer_kind: "service",
        consumer_id: serviceId,
        target_service_id: targetId,
      });
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["graph", serviceId] }),
  });

  if (graph.isLoading) return <p>{t("agentGraph.loading")}</p>;
  if (graph.error) return <ErrorText error={graph.error} />;
  const g = graph.data!;

  // Filters only hide side nodes; the center agent is always shown.
  const q = search.trim().toLowerCase();
  const visible = new Set(
    g.nodes
      .filter(
        (n) =>
          n.role === "center" ||
          ((n.data.kind === "client" || types.has(n.data.type)) &&
            (!q || `${n.data.namespace}/${n.data.alias} ${n.data.name}`.toLowerCase().includes(q))),
      )
      .map((n) => n.id),
  );
  const filtered: GraphDTO = {
    nodes: g.nodes.filter((n) => visible.has(n.id)),
    edges: g.edges.filter((e) => visible.has(e.source) && visible.has(e.target)),
  };
  const nodes = toFlowNodes(agentLayout(filtered));
  const edges = toFlowEdges(filtered, t);
  const counts = {
    outbound: g.nodes.filter((n) => n.role === "outbound").length,
    available: g.nodes.filter((n) => n.role === "available").length,
    inbound: g.nodes.filter((n) => n.role === "inbound").length,
  };

  return (
    <div className="agent-graph">
      <div className="toolbar">
        {TYPES.map((type) => (
          <label key={type}>
            <input
              type="checkbox"
              checked={types.has(type)}
              onChange={() => {
                const next = new Set(types);
                if (next.has(type)) next.delete(type);
                else next.add(type);
                setTypes(next);
              }}
            />{" "}
            {t(`types.${type}`)}
          </label>
        ))}
        <input placeholder={t("agentGraph.searchPlaceholder")} value={search} onChange={(e) => setSearch(e.target.value)} />
        <span className="muted">
          {t("agentGraph.counts", { enabled: counts.outbound, available: counts.available, inbound: counts.inbound })}
        </span>
      </div>
      <div className="flow">
        <ReactFlow
            forceColorMode={colorScheme ?? "light"}
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          fitView
          nodesDraggable={false}
          onEdgeClick={async (_, e) => {
            const edge = e as Edge<GraphEdgeDTO["data"]>;
            if (edge.data?.status === "active") setSelected(edge.data);
            else if (await confirm({ title: t("agentGraph.confirmEnable"), confirmLabel: t("common.enable") })) enable.mutate(edge);
          }}
        >
          <Background />
          <Controls showInteractive={false} />
        </ReactFlow>
      </div>
      {selected?.connection_id && <ConnectionCalls connectionId={selected.connection_id} onClose={() => setSelected(null)} />}
    </div>
  );
}

function ConnectionCalls({ connectionId, onClose }: { connectionId: string; onClose: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const calls = useQuery({
    queryKey: ["calls", connectionId],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?connection_id=${connectionId}&limit=20`),
  });
  const disable = useMutation({
    mutationFn: () => api.patch(`/api/v1/connections/${connectionId}`, { status: "inactive" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["graph"] });
      onClose();
    },
  });
  return (
    <div className="side-panel">
      <div className="row">
        <h3>{t("agentGraph.lastCalls")}</h3>
        <Button size="small" variant="outlined" onClick={() => disable.mutate()}>{t("agentGraph.disableConnection")}</Button>
        <Button size="small" variant="outlined" onClick={onClose}>{t("common.close")}</Button>
      </div>
      <CallsTable calls={calls.data ?? []} />
    </div>
  );
}

export function CallsTable({ calls }: { calls: CallLog[] }) {
  const { t } = useTranslation();
  if (!calls.length) return <p className="muted">{t("calls.empty")}</p>;
  return (
    <table>
      <thead>
        <tr>
          <th>{t("calls.columns.when")}</th>
          <th>{t("calls.columns.protocol")}</th>
          <th>{t("calls.columns.method")}</th>
          <th>{t("calls.columns.status")}</th>
          <th>{t("calls.columns.latency")}</th>
          <th>{t("calls.columns.error")}</th>
        </tr>
      </thead>
      <tbody>
        {calls.map((c) => (
          <tr key={c.id}>
            <td>{formatDateTime(c.created_at)}</td>
            <td>{c.protocol}</td>
            <td>{c.method}</td>
            <td>{c.status_code}</td>
            <td>{t("calls.latency", { value: c.latency_ms })}</td>
            <td>{c.error}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
