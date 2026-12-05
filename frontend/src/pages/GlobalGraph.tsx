import { Background, Controls, MiniMap, ReactFlow } from "@xyflow/react";
import { useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useColorScheme } from "@mui/material";
import { api, type GraphDTO } from "../api";
import { ErrorText, Section } from "../components/common";
import { nodeTypes, toFlowEdges, toFlowNodes } from "../components/graph";
import { globalLayout } from "../layout";

export function GlobalGraphPage() {
  const { t } = useTranslation();
  const { colorScheme } = useColorScheme();
  const navigate = useNavigate();
  const graph = useQuery({ queryKey: ["graph", "global"], queryFn: () => api.get<GraphDTO>("/api/v1/graph") });
  return (
    <Section title={t("graph.title")}>
      <p className="muted">{t("graph.hint")}</p>
      <ErrorText error={graph.error} />
      {graph.data && (
        <div className="flow tall">
          <ReactFlow
            forceColorMode={colorScheme ?? "light"}
            nodes={toFlowNodes(globalLayout(graph.data))}
            edges={toFlowEdges(graph.data, t)}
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
