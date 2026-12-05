import { Handle, Position, type Edge, type Node, type NodeProps } from "@xyflow/react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { GraphDTO, GraphEdgeDTO, GraphNodeDTO } from "../api";
import type { LiveResponse } from "../observability/types";
import { fmtRate } from "../observability/format";
import type { Direction, Positioned } from "../layout";
import { HealthChip } from "../ui";

export type GwNode = Node<GraphNodeDTO["data"] & { role: GraphNodeDTO["role"]; direction: Direction }, "gw">;

const KNOWN_TYPES = ["a2a", "mcp", "rest", "app", "user"] as const;
type KnownType = (typeof KNOWN_TYPES)[number];
const isKnownType = (t: string): t is KnownType => (KNOWN_TYPES as readonly string[]).includes(t);

export function GatewayNode({ data }: NodeProps<GwNode>) {
  const { t } = useTranslation();
  const vertical = data.direction === "vertical";
  return (
    <div className={`gw-node type-${data.type} role-${data.role} status-${data.status}${data.health ? ` health-${data.health}` : ""}`}>
      <Handle type="target" position={vertical ? Position.Top : Position.Left} />
      <div className="gw-node-head">
        <div className="gw-node-name">{data.name}</div>
        {data.kind === "service" && data.health && (
          <HealthChip
            dense
            health={{ health_status: data.health, health_error: data.health_error, health_checked_at: data.health_checked_at }}
          />
        )}
      </div>
      <div className="gw-node-meta">
        <span className="badge">{isKnownType(data.type) ? t(`types.${data.type}`) : data.type}</span> {data.namespace}/{data.alias}
      </div>
      <Handle type="source" position={vertical ? Position.Bottom : Position.Right} />
    </div>
  );
}

export const nodeTypes = { gw: GatewayNode };

export function toFlowNodes(nodes: Positioned[], direction: Direction = "horizontal"): GwNode[] {
  return nodes.map((n) => ({
    id: n.id,
    type: "gw",
    position: n.position,
    data: { ...n.data, role: n.role, direction },
  }));
}

/**
 * Edges for React Flow. With live traffic, an enabled connection that had calls
 * in the last 10 seconds is animated, gets thicker with its calls per second and
 * shows the rate; one with failures in the last minute turns red.
 */
export function toFlowEdges(g: GraphDTO, t: TFunction, live?: LiveResponse): Edge<GraphEdgeDTO["data"]>[] {
  return g.edges.map((e) => {
    const enabled = e.data.status === "active";
    const rate = enabled && e.data.connection_id ? live?.connections[e.data.connection_id] : undefined;
    const busy = !!rate && rate.rps_10s > 0;
    const failing = !!rate && rate.errors_60s > 0;
    const width = busy ? 2 + Math.min(4, Math.log2(1 + rate.rps_10s)) : 2;
    let label: string | undefined;
    if (!enabled) label = e.data.status === "available" ? t("agentGraph.edgeEnable") : t("agentGraph.edgeInactive");
    else if (busy) label = t("graph.edgeRate", { value: fmtRate(rate.rps_10s) });
    return {
      id: e.id,
      source: e.source,
      target: e.target,
      data: e.data,
      animated: busy,
      className: `edge-${e.data.status}${busy ? " edge-busy" : ""}${failing ? " edge-failing" : ""}`,
      // Solid = enabled; dashed = available or inactive.
      style: enabled
        ? { stroke: failing ? "var(--danger)" : "var(--accent)", strokeWidth: width }
        : { strokeDasharray: "6 6" },
      label,
      labelStyle: failing ? { fill: "var(--danger)", fontWeight: 600 } : busy ? { fontWeight: 600 } : undefined,
    };
  });
}
