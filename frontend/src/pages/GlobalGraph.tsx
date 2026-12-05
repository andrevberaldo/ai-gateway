import { Background, Controls, MiniMap, ReactFlow } from "@xyflow/react";
import { useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api, type GraphDTO } from "../api";
import { ErrorText, Section } from "../components/common";
import { nodeTypes, toFlowEdges, toFlowNodes } from "../components/graph";
import { globalLayout } from "../layout";

export function GlobalGraphPage() {
  const navigate = useNavigate();
  const graph = useQuery({ queryKey: ["graph", "global"], queryFn: () => api.get<GraphDTO>("/api/v1/graph") });
  return (
    <Section title="Grafo geral">
      <p className="muted">Clique num agente para abrir a visão dele. Setas tracejadas são conexões inativas.</p>
      <ErrorText error={graph.error} />
      {graph.data && (
        <div className="flow tall">
          <ReactFlow
            nodes={toFlowNodes(globalLayout(graph.data))}
            edges={toFlowEdges(graph.data)}
            nodeTypes={nodeTypes}
            fitView
            onNodeClick={(_, n) => {
              const [kind, id] = n.id.split(":");
              if (kind === "service") navigate(`/services/${id}`);
            }}
          >
            <Background />
            <MiniMap />
            <Controls />
          </ReactFlow>
        </div>
      )}
    </Section>
  );
}
