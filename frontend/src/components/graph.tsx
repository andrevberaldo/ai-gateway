import { Handle, Position, type Edge, type Node, type NodeProps } from "@xyflow/react";
import type { GraphDTO, GraphEdgeDTO, GraphNodeDTO } from "../api";
import type { Positioned } from "../layout";

export type GwNode = Node<GraphNodeDTO["data"] & { role: GraphNodeDTO["role"] }, "gw">;

const TYPE_LABEL: Record<string, string> = { a2a: "A2A", mcp: "MCP", rest: "REST", app: "app", user: "usuário" };

export function GatewayNode({ data }: NodeProps<GwNode>) {
  return (
    <div className={`gw-node type-${data.type} role-${data.role} status-${data.status}`}>
      <Handle type="target" position={Position.Left} />
      <div className="gw-node-name">{data.name}</div>
      <div className="gw-node-meta">
        <span className="badge">{TYPE_LABEL[data.type] ?? data.type}</span> {data.namespace}/{data.alias}
      </div>
      <Handle type="source" position={Position.Right} />
    </div>
  );
}

export const nodeTypes = { gw: GatewayNode };

export function toFlowNodes(nodes: Positioned[]): GwNode[] {
  return nodes.map((n) => ({
    id: n.id,
    type: "gw",
    position: n.position,
    data: { ...n.data, role: n.role },
  }));
}

export function toFlowEdges(g: GraphDTO): Edge<GraphEdgeDTO["data"]>[] {
  return g.edges.map((e) => {
    const enabled = e.data.status === "active";
    return {
      id: e.id,
      source: e.source,
      target: e.target,
      data: e.data,
      className: `edge-${e.data.status}`,
      // Sólida = habilitada; tracejada = disponível ou inativa.
      style: enabled ? { stroke: "var(--accent)", strokeWidth: 2 } : { strokeDasharray: "6 6" },
      label: enabled ? undefined : e.data.status === "available" ? "habilitar" : "inativa",
    };
  });
}
