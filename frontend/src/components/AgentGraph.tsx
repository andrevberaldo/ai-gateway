import { useState } from "react";
import { Background, Controls, ReactFlow, type Edge } from "@xyflow/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Chip, Skeleton, Stack, TextField, Typography, useColorScheme, useMediaQuery, useTheme } from "@mui/material";
import ReceiptIcon from "@mui/icons-material/ReceiptLongOutlined";
import LinkIcon from "@mui/icons-material/AddLink";
import { useDialogs } from "../ui";
import { ConnectionCallsSheet } from "./ConnectionCallsSheet";
import { NodeSheet } from "./NodeSheet";
import { GraphFrame } from "./GraphFrame";
import { api, type GraphDTO, type GraphEdgeDTO, type GraphNodeDTO, type ServiceType } from "../api";
import { agentLayout } from "../layout";
import { ErrorText } from "./common";
import { nodeTypes, toFlowEdges, toFlowNodes } from "./graph";
import { useLive } from "../observability/useLive";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

/**
 * Agent view: solid arrows are enabled connections, dashed ones are available
 * services (or inactive connections). Tapping a node opens its details; tapping
 * a dashed arrow enables it. Vertical on phones, horizontal on desktop.
 */
export function AgentGraph({ serviceId }: { serviceId: string }) {
  const { t } = useTranslation();
  const { colorScheme } = useColorScheme();
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  const direction = desktop ? "horizontal" : "vertical";
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const [types, setTypes] = useState<Set<string>>(new Set(TYPES));
  const [search, setSearch] = useState("");
  const [callsOf, setCallsOf] = useState<string | null>(null);
  const [node, setNode] = useState<GraphNodeDTO | null>(null);

  const live = useLive();
  const graph = useQuery({
    queryKey: ["graph", serviceId],
    queryFn: () => api.get<GraphDTO>(`/api/v1/services/${serviceId}/graph`),
    refetchInterval: 15_000, // health changes on its own
  });

  const enable = useMutation({
    mutationFn: async ({ edge, targetId }: { edge?: GraphEdgeDTO["data"]; targetId: string }) => {
      if (edge?.status === "inactive" && edge.connection_id) {
        return api.patch(`/api/v1/connections/${edge.connection_id}`, { status: "active" });
      }
      return api.post("/api/v1/connections", {
        consumer_kind: "service",
        consumer_id: serviceId,
        target_service_id: targetId,
      });
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["graph"] });
      qc.invalidateQueries({ queryKey: ["connections"] });
    },
  });
  const askEnable = async (edge: GraphEdgeDTO["data"] | undefined, targetId: string) => {
    if (await confirm({ title: t("agentGraph.confirmEnable"), confirmLabel: t("common.enable") })) {
      enable.mutate({ edge, targetId });
      setNode(null);
    }
  };

  if (graph.isLoading) return <Skeleton variant="rounded" height={desktop ? 460 : 400} />;
  if (graph.error) return <ErrorText error={graph.error} />;
  const g = graph.data!;
  const center = g.nodes.find((n) => n.role === "center");

  // Filters only hide side nodes; the center agent is always shown.
  const q = search.trim().toLowerCase();
  const visible = new Set(
    g.nodes
      .filter(
        (n) =>
          n.role === "center" ||
          ((n.data.kind === "client" || types.has(n.data.type)) &&
            (!q || `${n.data.namespace}/${n.data.alias} ${n.data.name}`.toLowerCase().includes(q))),
      )
      .map((n) => n.id),
  );
  const filtered: GraphDTO = {
    nodes: g.nodes.filter((n) => visible.has(n.id)),
    edges: g.edges.filter((e) => visible.has(e.source) && visible.has(e.target)),
  };
  const nodes = toFlowNodes(agentLayout(filtered, direction), direction);
  const edges = toFlowEdges(filtered, t, live.data);
  const counts = {
    outbound: g.nodes.filter((n) => n.role === "outbound").length,
    available: g.nodes.filter((n) => n.role === "available").length,
    inbound: g.nodes.filter((n) => n.role === "inbound").length,
  };
  const edgeOf = (n: GraphNodeDTO) => g.edges.find((e) => e.source === n.id || e.target === n.id)?.data;
  const nodeEdge = node ? edgeOf(node) : undefined;

  return (
    <div>
      <Stack direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ mb: 1.5, alignItems: { sm: "center" } }}>
        <Stack direction="row" spacing={1}>
          {TYPES.map((type) => {
            const on = types.has(type);
            return (
              <Chip
                key={type}
                label={t(`types.${type}`)}
                clickable
                color={on ? "primary" : "default"}
                variant={on ? "filled" : "outlined"}
                aria-pressed={on}
                onClick={() => {
                  const next = new Set(types);
                  if (next.has(type)) next.delete(type);
                  else next.add(type);
                  setTypes(next);
                }}
              />
            );
          })}
        </Stack>
        <TextField
          size="small"
          placeholder={t("agentGraph.searchPlaceholder")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          sx={{ flexGrow: 1, maxWidth: { sm: 280 } }}
        />
        <Typography variant="body2" color="text.secondary">
          {t("agentGraph.counts", { enabled: counts.outbound, available: counts.available, inbound: counts.inbound })}
        </Typography>
      </Stack>
      <GraphFrame title={center?.data.name ?? t("serviceDetail.viewGraph")} height={{ xs: "62svh", md: 460 }}>
        {(fullscreen) => (
          <ReactFlow
            key={`${direction}-${fullscreen}`}
            forceColorMode={colorScheme ?? "light"}
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            fitView
            fitViewOptions={{ padding: 0.15, maxZoom: 1 }}
            minZoom={0.2}
            nodesDraggable={false}
            nodesConnectable={false}
            onNodeClick={(_, n) => {
              const dto = g.nodes.find((x) => x.id === n.id);
              if (dto && dto.role !== "center") setNode(dto);
            }}
            onEdgeClick={async (_, e) => {
              const edge = e as Edge<GraphEdgeDTO["data"]>;
              if (edge.data?.status === "active") setCallsOf(edge.data.connection_id ?? null);
              else await askEnable(edge.data, edge.target.split(":")[1]);
            }}
          >
            <Background />
            <Controls showInteractive={false} />
          </ReactFlow>
        )}
      </GraphFrame>
      <NodeSheet node={node} onClose={() => setNode(null)} connectionStatus={nodeEdge?.status}>
        {node && node.role !== "inbound" && nodeEdge?.status === "active" && nodeEdge.connection_id && (
          <Button
            variant="contained"
            startIcon={<ReceiptIcon />}
            onClick={() => {
              setCallsOf(nodeEdge.connection_id!);
              setNode(null);
            }}
          >
            {t("agentGraph.lastCalls")}
          </Button>
        )}
        {node && node.role !== "inbound" && nodeEdge?.status !== "active" && (
          <Button variant="contained" startIcon={<LinkIcon />} onClick={() => askEnable(nodeEdge, node.data.entity_id)}>
            {t("graph.enableConnection")}
          </Button>
        )}
      </NodeSheet>
      <ConnectionCallsSheet connectionId={callsOf} title={t("agentGraph.lastCalls")} onClose={() => setCallsOf(null)} />
    </div>
  );
}
