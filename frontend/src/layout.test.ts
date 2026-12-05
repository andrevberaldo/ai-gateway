import { describe, expect, it } from "vitest";
import type { GraphDTO, GraphNodeDTO, GraphRole } from "./api";
import { agentLayout, globalLayout } from "./layout";

const node = (id: string, role: GraphRole): GraphNodeDTO => ({
  id,
  role,
  data: { kind: "service", entity_id: id, type: "a2a", namespace: "andre", alias: id, name: id, status: "active" },
});

describe("agentLayout", () => {
  const g: GraphDTO = {
    nodes: [node("echo", "center"), node("app", "inbound"), node("calc", "outbound"), node("crm", "available"), node("api", "outbound")],
    edges: [],
  };
  const pos = Object.fromEntries(agentLayout(g).map((n) => [n.id, n.position]));

  it("puts inbound on the left, the agent in the center and outbound on the right", () => {
    expect(pos.app.x).toBeLessThan(pos.echo.x);
    expect(pos.calc.x).toBeGreaterThan(pos.echo.x);
    expect(pos.crm.x).toBe(pos.calc.x);
  });

  it("lists enabled connections before available ones", () => {
    expect(pos.calc.y).toBeLessThan(pos.crm.y);
    expect(pos.api.y).toBeLessThan(pos.crm.y);
  });

  it("centers the agent on the tallest column", () => {
    expect(pos.echo.y).toBe(pos.api.y);
  });
});

describe("globalLayout", () => {
  it("places the target to the right of the consumer", () => {
    const g: GraphDTO = {
      nodes: [node("a", "node"), node("b", "node")],
      edges: [{ id: "e", source: "a", target: "b", data: { status: "active" } }],
    };
    const [a, b] = globalLayout(g);
    expect(b.position.x).toBeGreaterThan(a.position.x);
  });
});
