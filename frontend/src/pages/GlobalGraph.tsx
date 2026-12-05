import { useMemo, useState } from "react";
import { Background, Controls, MiniMap, ReactFlow } from "@xyflow/react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Skeleton, TextField, useColorScheme, useMediaQuery, useTheme } from "@mui/material";
import { api, type GraphDTO, type GraphNodeDTO } from "../api";
import { ErrorText } from "../components/common";
import { GraphFrame } from "../components/GraphFrame";
import { NodeSheet } from "../components/NodeSheet";
import { nodeTypes, toFlowEdges, toFlowNodes } from "../components/graph";
import { useLive } from "../observability/useLive";
import { filterGraph } from "../components/groupGraph";
import { globalLayout } from "../layout";
import { EmptyState, PageHeader } from "../ui";

export function GlobalGraphPage() {
  const { t } = useTranslation();
  const { colorScheme } = useColorScheme();
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  const direction = desktop ? "horizontal" : "vertical";
  const [search, setSearch] = useState("");
  const [node, setNode] = useState<GraphNodeDTO | null>(null);
  const graph = useQuery({
    queryKey: ["graph", "global"],
    queryFn: () => api.get<GraphDTO>("/api/v1/graph"),
    refetchInterval: 15_000, // health changes on its own
  });

  const shown = useMemo(() => (graph.data ? filterGraph(graph.data, search) : null), [graph.data, search]);
  const flowNodes = useMemo(() => (shown ? toFlowNodes(globalLayout(shown, direction), direction) : []), [shown, direction]);
  const live = useLive();
  const flowEdges = shown ? toFlowEdges(shown, t, live.data) : [];

  return (
    <>
      <PageHeader title={t("graph.title")} subtitle={t("graph.hint")} />
      <TextField
        size="small"
        placeholder={t("graph.searchPlaceholder")}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        sx={{ maxWidth: { md: 320 } }}
      />
      <ErrorText error={graph.error} />
      {graph.isLoading && <Skeleton variant="rounded" height={400} />}
      {shown && shown.nodes.length === 0 && <EmptyState title={t("graph.empty")} />}
      {shown && shown.nodes.length > 0 && (
        <GraphFrame title={t("graph.title")} height={{ xs: "calc(100svh - 260px)", md: "calc(100vh - 220px)" }}>
          {(fullscreen) => (
            <ReactFlow
              key={`${direction}-${fullscreen}-${search}`}
              forceColorMode={colorScheme ?? "light"}
              nodes={flowNodes}
              edges={flowEdges}
              nodeTypes={nodeTypes}
              fitView
              fitViewOptions={{ padding: 0.15, maxZoom: 1 }}
              minZoom={0.1}
              nodesDraggable={false}
              nodesConnectable={false}
              onNodeClick={(_, n) => setNode(graph.data!.nodes.find((x) => x.id === n.id) ?? null)}
            >
              <Background />
              {desktop && <MiniMap pannable zoomable />}
              <Controls showInteractive={false} />
            </ReactFlow>
          )}
        </GraphFrame>
      )}
      <NodeSheet node={node} onClose={() => setNode(null)} />
    </>
  );
}
