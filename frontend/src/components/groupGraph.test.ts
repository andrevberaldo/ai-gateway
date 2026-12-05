import { describe, expect, it } from "vitest";
import type { GraphDTO, GraphNodeDTO } from "../api";
import { filterGraph, groupGraph } from "./groupGraph";

const node = (id: string, role: GraphNodeDTO["role"], alias: string): GraphNodeDTO => ({
  id,
  role,
  data: { kind: "service", entity_id: id, type: "mcp", namespace: "ns", alias, name: alias, status: "active" },
});

const g: GraphDTO = {
  nodes: [node("c", "center", "me"), node("a", "outbound", "zeta"), node("b", "outbound", "alpha"), node("d", "available", "calc"), node("e", "inbound", "echo")],
  edges: [
    { id: "1", source: "c", target: "a", data: { connection_id: "x", status: "active" } },
    { id: "2", source: "c", target: "b", data: { connection_id: "y", status: "inactive" } },
    { id: "3", source: "c", target: "d", data: { status: "available" } },
    { id: "4", source: "e", target: "c", data: { connection_id: "z", status: "active" } },
  ],
};

describe("groupGraph", () => {
  it("groups nodes by role, sorted by alias, with their edge", () => {
    const groups = groupGraph(g);
    expect(groups.outbound.map((r) => r.node.data.alias)).toEqual(["alpha", "zeta"]);
    expect(groups.outbound[0].edge?.data.status).toBe("inactive");
    expect(groups.available.map((r) => r.node.id)).toEqual(["d"]);
    expect(groups.inbound[0].edge?.data.connection_id).toBe("z");
  });

  it("filters by alias or name, never returning the center", () => {
    const groups = groupGraph(g, "ec");
    expect(groups.inbound.map((r) => r.node.id)).toEqual(["e"]);
    expect(groups.outbound).toEqual([]);
  });
});

describe("filterGraph", () => {
  it("keeps matches and their direct neighbors", () => {
    const out = filterGraph(g, "echo");
    expect(out.nodes.map((n) => n.id).sort()).toEqual(["c", "e"]);
    expect(out.edges.map((e) => e.id)).toEqual(["4"]);
  });

  it("returns the whole graph for an empty search", () => {
    expect(filterGraph(g, "  ")).toBe(g);
  });
});
