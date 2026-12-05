import { useState } from "react";
import { Background, Controls, ReactFlow, type Edge } from "@xyflow/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type CallLog, type GraphDTO, type GraphEdgeDTO, type ServiceType } from "../api";
import { agentLayout } from "../layout";
import { nodeTypes, toFlowEdges, toFlowNodes } from "./graph";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

/**
 * Visão por agente: setas sólidas são conexões habilitadas, tracejadas são
 * serviços disponíveis (ou conexões inativas). Clicar numa tracejada habilita.
 */
export function AgentGraph({ serviceId }: { serviceId: string }) {
  const qc = useQueryClient();
  const [types, setTypes] = useState<Set<string>>(new Set(TYPES));
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<GraphEdgeDTO["data"] | null>(null);
  const [error, setError] = useState("");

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
    onError: (err: Error) => setError(err.message),
  });

  if (graph.isLoading) return <p>Carregando grafo...</p>;
  if (graph.error) return <p className="error">{(graph.error as Error).message}</p>;
  const g = graph.data!;

  // Filtros só escondem nós laterais; o agente central sempre aparece.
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
  const edges = toFlowEdges(filtered);
  const counts = {
    outbound: g.nodes.filter((n) => n.role === "outbound").length,
    available: g.nodes.filter((n) => n.role === "available").length,
    inbound: g.nodes.filter((n) => n.role === "inbound").length,
  };

  return (
    <div className="agent-graph">
      <div className="toolbar">
        {TYPES.map((t) => (
          <label key={t}>
            <input
              type="checkbox"
              checked={types.has(t)}
              onChange={() => {
                const next = new Set(types);
                if (next.has(t)) next.delete(t);
                else next.add(t);
                setTypes(next);
              }}
            />{" "}
            {t.toUpperCase()}
          </label>
        ))}
        <input placeholder="buscar por alias" value={search} onChange={(e) => setSearch(e.target.value)} />
        <span className="muted">
          {counts.outbound} habilitada(s) · {counts.available} disponível(is) · {counts.inbound} de entrada
        </span>
      </div>
      {error && <p className="error">{error}</p>}
      <div className="flow">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          fitView
          nodesDraggable={false}
          onEdgeClick={(_, e) => {
            setError("");
            const edge = e as Edge<GraphEdgeDTO["data"]>;
            if (edge.data?.status === "active") setSelected(edge.data);
            else if (confirm("Habilitar esta conexão?")) enable.mutate(edge);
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
        <h3>Últimas chamadas da conexão</h3>
        <button onClick={() => disable.mutate()}>Desativar conexão</button>
        <button onClick={onClose}>Fechar</button>
      </div>
      <CallsTable calls={calls.data ?? []} />
    </div>
  );
}

export function CallsTable({ calls }: { calls: CallLog[] }) {
  if (!calls.length) return <p className="muted">Nenhuma chamada ainda.</p>;
  return (
    <table>
      <thead>
        <tr>
          <th>Quando</th>
          <th>Protocolo</th>
          <th>Método</th>
          <th>Status</th>
          <th>Latência</th>
          <th>Erro</th>
        </tr>
      </thead>
      <tbody>
        {calls.map((c) => (
          <tr key={c.id}>
            <td>{new Date(c.created_at).toLocaleString("pt-BR")}</td>
            <td>{c.protocol}</td>
            <td>{c.method}</td>
            <td>{c.status_code}</td>
            <td>{c.latency_ms} ms</td>
            <td>{c.error}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
