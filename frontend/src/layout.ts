// Node positions for the graphs. Pure functions, to keep them easy to test.
import dagre from "@dagrejs/dagre";
import type { GraphDTO, GraphNodeDTO } from "./api";

export const NODE_W = 200;
export const NODE_H = 56;
const ROW = 76;
const COL = 340;

export interface Positioned extends GraphNodeDTO {
  position: { x: number; y: number };
}

/**
 * Agent view: the agent in the center, its consumers on the left and, on the
 * right, first what it already consumes and then what it can enable.
 */
export function agentLayout(g: GraphDTO): Positioned[] {
  const left = g.nodes.filter((n) => n.role === "inbound");
  const right = [
    ...g.nodes.filter((n) => n.role === "outbound"),
    ...g.nodes.filter((n) => n.role === "available"),
  ];
  const tallest = Math.max(left.length, right.length, 1);
  const centerY = ((tallest - 1) * ROW) / 2;
  const column = (nodes: GraphNodeDTO[], x: number): Positioned[] => {
    const offset = centerY - ((nodes.length - 1) * ROW) / 2;
    return nodes.map((n, i) => ({ ...n, position: { x, y: offset + i * ROW } }));
  };
  const center = g.nodes.filter((n) => n.role === "center");
  return [...column(left, 0), ...column(center, COL), ...column(right, COL * 2)];
}

/** Global graph: automatic left-to-right layout with dagre. */
export function globalLayout(g: GraphDTO): Positioned[] {
  const d = new dagre.graphlib.Graph();
  d.setGraph({ rankdir: "LR", nodesep: 24, ranksep: 120 });
  d.setDefaultEdgeLabel(() => ({}));
  g.nodes.forEach((n) => d.setNode(n.id, { width: NODE_W, height: NODE_H }));
  g.edges.forEach((e) => d.setEdge(e.source, e.target));
  dagre.layout(d);
  return g.nodes.map((n) => {
    const p = d.node(n.id);
    return { ...n, position: { x: p.x - NODE_W / 2, y: p.y - NODE_H / 2 } };
  });
}
