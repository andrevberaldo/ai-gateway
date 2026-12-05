// Node positions for the graphs. Pure functions, to keep them easy to test.
import dagre from "@dagrejs/dagre";
import type { GraphDTO, GraphNodeDTO } from "./api";

export const NODE_W = 200;
export const NODE_H = 56;
const ROW = 76;
const COL = 340;
// Vertical (phone) layout: nodes in rows, a few per row.
const V_GAP_X = 16;
const V_ROW = 80;
const V_BAND = 120;

export type Direction = "horizontal" | "vertical";

export interface Positioned extends GraphNodeDTO {
  position: { x: number; y: number };
}

/**
 * Agent view: the agent in the center, its consumers on the left and, on the
 * right, first what it already consumes and then what it can enable.
 */
export function agentLayout(g: GraphDTO, direction: Direction = "horizontal", perRow = 2): Positioned[] {
  if (direction === "vertical") return agentLayoutVertical(g, perRow);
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

/**
 * Phone version of the agent view: consumers on top, the agent in the middle
 * and what it consumes or can enable below, `perRow` nodes per row.
 */
function agentLayoutVertical(g: GraphDTO, perRow: number): Positioned[] {
  const top = g.nodes.filter((n) => n.role === "inbound");
  const bottom = [
    ...g.nodes.filter((n) => n.role === "outbound"),
    ...g.nodes.filter((n) => n.role === "available"),
  ];
  const center = g.nodes.filter((n) => n.role === "center");
  const width = perRow * NODE_W + (perRow - 1) * V_GAP_X;
  const grid = (nodes: GraphNodeDTO[], y0: number): Positioned[] =>
    nodes.map((n, i) => {
      const row = Math.floor(i / perRow);
      const inRow = Math.min(perRow, nodes.length - row * perRow);
      const rowWidth = inRow * NODE_W + (inRow - 1) * V_GAP_X;
      const col = i % perRow;
      return { ...n, position: { x: (width - rowWidth) / 2 + col * (NODE_W + V_GAP_X), y: y0 + row * V_ROW } };
    });
  const rows = (n: number) => Math.ceil(n / perRow);
  const centerY = top.length ? (rows(top.length) - 1) * V_ROW + V_BAND : 0;
  return [
    ...grid(top, 0),
    ...center.map((n) => ({ ...n, position: { x: (width - NODE_W) / 2, y: centerY } })),
    ...grid(bottom, centerY + V_BAND),
  ];
}

/** Global graph: automatic layout with dagre, left to right or top to bottom. */
export function globalLayout(g: GraphDTO, direction: Direction = "horizontal"): Positioned[] {
  const d = new dagre.graphlib.Graph();
  d.setGraph(
    direction === "vertical"
      ? { rankdir: "TB", nodesep: 16, ranksep: 80 }
      : { rankdir: "LR", nodesep: 24, ranksep: 120 },
  );
  d.setDefaultEdgeLabel(() => ({}));
  g.nodes.forEach((n) => d.setNode(n.id, { width: NODE_W, height: NODE_H }));
  g.edges.forEach((e) => d.setEdge(e.source, e.target));
  dagre.layout(d);
  return g.nodes.map((n) => {
    const p = d.node(n.id);
    return { ...n, position: { x: p.x - NODE_W / 2, y: p.y - NODE_H / 2 } };
  });
}
