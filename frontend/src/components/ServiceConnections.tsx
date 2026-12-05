import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Box,
  Button,
  List,
  ListItem,
  ListItemButton,
  ListItemText,
  ListSubheader,
  Paper,
  Skeleton,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
  useMediaQuery,
  useTheme,
} from "@mui/material";
import ListIcon from "@mui/icons-material/ViewList";
import GraphIcon from "@mui/icons-material/Hub";
import { api, type GraphDTO, type GraphNodeDTO } from "../api";
import { GROUPS, groupGraph, type Row } from "./groupGraph";
import { EmptyState, StatusChip, TypeChip, useDialogs } from "../ui";
import { AgentGraph } from "./AgentGraph";
import { ConnectionCallsSheet } from "./ConnectionCallsSheet";
import { ErrorText } from "./common";
import { MONO_FONT } from "../theme/theme";

type View = "list" | "graph";
/**
 * Who this service talks to and who talks to it, as a grouped list (default on
 * phones) or as the graph (default on desktop).
 */
export function ServiceConnections({ serviceId, isAgent }: { serviceId: string; isAgent: boolean }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  const [view, setView] = useState<View>(desktop ? "graph" : "list");

  return (
    <Box>
      <Stack direction="row" sx={{ alignItems: "center", mb: 1.5 }}>
        <Typography variant="body2" color="text.secondary" sx={{ flexGrow: 1 }}>
          {isAgent ? t("serviceDetail.agentViewHint") : t("serviceDetail.consumersHint")}
        </Typography>
        <ToggleButtonGroup
          size="small"
          exclusive
          value={view}
          onChange={(_, v: View | null) => v && setView(v)}
          aria-label={t("serviceDetail.view")}
        >
          <ToggleButton value="list" aria-label={t("serviceDetail.viewList")}>
            <ListIcon fontSize="small" sx={{ mr: 0.5 }} />
            {t("serviceDetail.viewList")}
          </ToggleButton>
          <ToggleButton value="graph" aria-label={t("serviceDetail.viewGraph")}>
            <GraphIcon fontSize="small" sx={{ mr: 0.5 }} />
            {t("serviceDetail.viewGraph")}
          </ToggleButton>
        </ToggleButtonGroup>
      </Stack>
      {view === "graph" ? <AgentGraph serviceId={serviceId} /> : <ConnectionsByGroup serviceId={serviceId} />}
    </Box>
  );
}

function ConnectionsByGroup({ serviceId }: { serviceId: string }) {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const [search, setSearch] = useState("");
  const [calls, setCalls] = useState<Row | null>(null);
  const graph = useQuery({
    queryKey: ["graph", serviceId],
    queryFn: () => api.get<GraphDTO>(`/api/v1/services/${serviceId}/graph`),
    refetchInterval: 15_000, // health changes on its own
  });
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["graph"] });
    qc.invalidateQueries({ queryKey: ["connections"] });
  };
  const enable = useMutation({
    mutationFn: (row: Row) =>
      row.edge?.data.connection_id
        ? api.patch(`/api/v1/connections/${row.edge.data.connection_id}`, { status: "active" })
        : api.post("/api/v1/connections", {
            consumer_kind: "service",
            consumer_id: serviceId,
            target_service_id: row.node.data.entity_id,
          }),
    onSuccess: invalidate,
  });

  if (graph.isLoading) return <Skeleton variant="rounded" height={160} />;
  if (graph.error) return <ErrorText error={graph.error} />;
  const groups = groupGraph(graph.data!, search);
  const total = GROUPS.reduce((n, k) => n + groups[k].length, 0);
  const ref = (n: GraphNodeDTO) => `${n.data.namespace}/${n.data.alias}`;

  return (
    <>
      <TextField
        size="small"
        fullWidth
        placeholder={t("agentGraph.searchPlaceholder")}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        sx={{ mb: 1.5 }}
      />
      {total === 0 ? (
        <Paper variant="outlined">
          <EmptyState title={t("serviceDetail.noConnections")} />
        </Paper>
      ) : (
        <Paper variant="outlined">
          {GROUPS.filter((k) => groups[k].length).map((k) => (
            <List key={k} dense disablePadding subheader={<ListSubheader>{t(`serviceDetail.groups.${k}`)}</ListSubheader>}>
              {groups[k].map((row) => {
                const n = row.node;
                const status = row.edge?.data.status ?? "available";
                const text = (
                  <ListItemText
                    primary={n.data.name || n.data.alias}
                    secondary={ref(n)}
                    slotProps={{ secondary: { sx: { fontFamily: MONO_FONT, fontSize: 12 } } }}
                  />
                );
                const chips = (
                  <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexShrink: 0 }}>
                    <TypeChip type={n.data.type} />
                    {status !== "available" && <StatusChip status={status} />}
                  </Stack>
                );
                // Active outbound connections open their latest calls.
                if (k === "outbound" && status === "active") {
                  return (
                    <ListItem key={n.id} disablePadding>
                      <ListItemButton onClick={() => setCalls(row)} sx={{ gap: 1 }}>
                        {text}
                        {chips}
                      </ListItemButton>
                    </ListItem>
                  );
                }
                const canEnable = k !== "inbound" && status !== "active";
                return (
                  <ListItem key={n.id} sx={{ gap: 1 }}>
                    {text}
                    {chips}
                    {canEnable && (
                      <Button
                        size="small"
                        onClick={async () => {
                          if (await confirm({ title: t("agentGraph.confirmEnable"), confirmLabel: t("common.enable") }))
                            enable.mutate(row);
                        }}
                      >
                        {t("common.enable")}
                      </Button>
                    )}
                  </ListItem>
                );
              })}
            </List>
          ))}
        </Paper>
      )}
      <ConnectionCallsSheet
        connectionId={calls?.edge?.data.connection_id ?? null}
        title={calls ? t("serviceDetail.callsTo", { name: ref(calls.node) }) : ""}
        onClose={() => setCalls(null)}
      />
    </>
  );
}
