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

  it("põe entrada à esquerda, o agente no centro e as saídas à direita", () => {
    expect(pos.app.x).toBeLessThan(pos.echo.x);
    expect(pos.calc.x).toBeGreaterThan(pos.echo.x);
    expect(pos.crm.x).toBe(pos.calc.x);
  });

  it("lista as habilitadas antes das disponíveis", () => {
    expect(pos.calc.y).toBeLessThan(pos.crm.y);
    expect(pos.api.y).toBeLessThan(pos.crm.y);
  });

  it("centraliza o agente na coluna mais alta", () => {
    expect(pos.echo.y).toBe(pos.api.y);
  });
});

describe("globalLayout", () => {
  it("posiciona o destino à direita do consumidor", () => {
    const g: GraphDTO = {
      nodes: [node("a", "node"), node("b", "node")],
      edges: [{ id: "e", source: "a", target: "b", data: { status: "active" } }],
    };
    const [a, b] = globalLayout(g);
    expect(b.position.x).toBeGreaterThan(a.position.x);
  });
});
