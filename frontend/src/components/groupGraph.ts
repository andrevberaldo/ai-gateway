import type { GraphDTO, GraphEdgeDTO, GraphNodeDTO } from "../api";

export type Group = "outbound" | "available" | "inbound";
export const GROUPS: Group[] = ["outbound", "available", "inbound"];

export interface Row {
  node: GraphNodeDTO;
  edge?: GraphEdgeDTO;
}

/** Split the service graph into "uses", "can use" and "used by", with the edge for each node. */
export function groupGraph(g: GraphDTO, search = ""): Record<Group, Row[]> {
  const q = search.trim().toLowerCase();
  const out: Record<Group, Row[]> = { outbound: [], available: [], inbound: [] };
  for (const node of g.nodes) {
    if (node.role !== "outbound" && node.role !== "available" && node.role !== "inbound") continue;
    const text = `${node.data.namespace}/${node.data.alias} ${node.data.name}`.toLowerCase();
    if (q && !text.includes(q)) continue;
    const edge = g.edges.find((e) => e.source === node.id || e.target === node.id);
    out[node.role].push({ node, edge });
  }
  for (const k of GROUPS) out[k].sort((a, b) => a.node.data.alias.localeCompare(b.node.data.alias));
  return out;
}

/**
 * Nodes whose alias or name match the search, plus their direct neighbors, so
 * a match is shown with its connections. An empty search keeps everything.
 */
export function filterGraph(g: GraphDTO, search: string): GraphDTO {
  const q = search.trim().toLowerCase();
  if (!q) return g;
  const hits = new Set(
    g.nodes.filter((n) => `${n.data.namespace}/${n.data.alias} ${n.data.name}`.toLowerCase().includes(q)).map((n) => n.id),
  );
  const keep = new Set(hits);
  for (const e of g.edges) {
    if (hits.has(e.source)) keep.add(e.target);
    if (hits.has(e.target)) keep.add(e.source);
  }
  return {
    nodes: g.nodes.filter((n) => keep.has(n.id)),
    edges: g.edges.filter((e) => keep.has(e.source) && keep.has(e.target)),
  };
}
