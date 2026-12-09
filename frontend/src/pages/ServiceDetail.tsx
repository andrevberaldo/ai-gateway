import { useState, type ReactNode } from "react";
import { Link as RouterLink, useNavigate, useParams, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Divider,
  IconButton,
  List,
  ListItem,
  ListItemText,
  Skeleton,
  Stack,
  Switch,
  Tab,
  Tabs,
  Typography,
} from "@mui/material";
import ArrowBack from "@mui/icons-material/ArrowBack";
import ExpandMore from "@mui/icons-material/ExpandMore";
import EditIcon from "@mui/icons-material/EditOutlined";
import RefreshIcon from "@mui/icons-material/Refresh";
import KeyIcon from "@mui/icons-material/KeyOutlined";
import BlockIcon from "@mui/icons-material/Block";
import CheckIcon from "@mui/icons-material/CheckCircleOutlineOutlined";
import DeleteIcon from "@mui/icons-material/DeleteOutlined";
import { api, type ServiceDetail } from "../api";
import { useUser } from "../App";
import { ServiceConnections } from "../components/ServiceConnections";
import { ServiceHealthCard } from "../components/ServiceHealthCard";
import { ObservabilityDashboard } from "../observability/ObservabilityDashboard";
import { ErrorText, SecretBox } from "../components/common";
import { formatDateTime } from "../i18n/format";
import { CopyField, HealthChip, RelativeTime, RowActions, StatusChip, TypeChip, useDialogs, VisibilityChip, type RowAction } from "../ui";

type TabKey = "overview" | "metrics" | "connections" | "descriptor";
const TABS: TabKey[] = ["overview", "metrics", "connections", "descriptor"];

export function ServiceDetailPage() {
  const { t } = useTranslation();
  const { confirm, prompt } = useDialogs();
  const { id } = useParams();
  const user = useUser();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const tab: TabKey = TABS.includes(params.get("tab") as TabKey) ? (params.get("tab") as TabKey) : "overview";
  const [secret, setSecret] = useState("");
  const detail = useQuery({
    queryKey: ["service", id],
    queryFn: () => api.get<ServiceDetail>(`/api/v1/services/${id}`),
    refetchInterval: 15_000, // health changes on its own
  });
  const refresh = () => qc.invalidateQueries({ queryKey: ["service", id] });

  const patch = useMutation({
    mutationFn: (body: object) => api.patch(`/api/v1/services/${id}`, body),
    onSuccess: () => {
      refresh();
      qc.invalidateQueries({ queryKey: ["services"] });
      qc.invalidateQueries({ queryKey: ["graph"] });
    },
  });
  const refetch = useMutation({ mutationFn: () => api.post(`/api/v1/services/${id}/refresh`), onSuccess: refresh });
  const rotate = useMutation({
    mutationFn: () => api.post<{ api_key: string }>(`/api/v1/services/${id}/credentials`, { kind: "inbound_api_key" }),
    onSuccess: (r) => setSecret(r.api_key),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/v1/services/${id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["services"] });
      navigate("/services");
    },
  });

  if (detail.isLoading)
    return (
      <Stack spacing={2}>
        <Skeleton variant="rounded" height={72} />
        <Skeleton variant="rounded" height={240} />
      </Stack>
    );
  if (detail.error) return <ErrorText error={detail.error} />;
  const { service: s, descriptor, gateway_url, mcp_url, history, has_outbound_auth } = detail.data!;
  const address = `${s.namespace}/${s.alias}`;
  const isAdmin = user.role === "admin";
  const canManage = isAdmin || user.id === s.owner_user_id;

  const actions: RowAction[] = [
    {
      label: t("serviceDetail.renameAlias"),
      icon: <EditIcon fontSize="small" />,
      onClick: async () => {
        const alias = await prompt({
          title: t("serviceDetail.renameAlias"),
          label: t("serviceDetail.newAliasPrompt"),
          initial: s.alias,
          confirmLabel: t("common.save"),
        });
        if (alias && alias !== s.alias) patch.mutate({ alias });
      },
    },
    { label: t("serviceDetail.refreshDescriptor"), icon: <RefreshIcon fontSize="small" />, onClick: () => refetch.mutate() },
    { label: t("serviceDetail.newApiKey"), icon: <KeyIcon fontSize="small" />, hidden: s.type !== "a2a", onClick: () => rotate.mutate() },
    {
      label: t("common.disable"),
      icon: <BlockIcon fontSize="small" />,
      hidden: s.status === "disabled",
      onClick: () => patch.mutate({ status: "disabled" }),
    },
    {
      label: t("serviceDetail.reactivate"),
      icon: <CheckIcon fontSize="small" />,
      hidden: s.status !== "disabled" || !isAdmin,
      onClick: () => patch.mutate({ status: "active" }),
    },
    {
      label: t("common.remove"),
      icon: <DeleteIcon fontSize="small" />,
      danger: true,
      onClick: async () => {
        if (await confirm({ title: t("common.confirmRemove", { name: address }), confirmLabel: t("common.remove"), danger: true }))
          remove.mutate();
      },
    },
  ];

  return (
    <>
      <Stack direction="row" spacing={1} sx={{ alignItems: "flex-start" }}>
        <IconButton component={RouterLink} to="/services" aria-label={t("serviceDetail.back")} sx={{ ml: -1, display: { xs: "none", md: "inline-flex" } }}>
          <ArrowBack />
        </IconButton>
        <Box sx={{ flexGrow: 1, minWidth: 0 }}>
          <Typography variant="h2" component="h1" sx={{ overflowWrap: "anywhere" }}>
            {s.name || s.alias}
          </Typography>
          <Stack direction="row" spacing={1} sx={{ mt: 0.75, alignItems: "center", flexWrap: "wrap", rowGap: 0.5 }}>
            <Typography variant="mono" color="text.secondary">
              {address}
            </Typography>
            <TypeChip type={s.type} />
            <VisibilityChip isPublic={s.public} />
            <StatusChip status={s.status} />
            <HealthChip health={s} />
          </Stack>
        </Box>
        {canManage && isAdmin && s.status === "pending" && (
          <Button variant="contained" onClick={() => patch.mutate({ status: "active" })}>
            {t("serviceDetail.approve")}
          </Button>
        )}
        {canManage && <RowActions actions={actions} label={t("serviceDetail.actions")} />}
      </Stack>

      {s.last_error && <Alert severity="error">{s.last_error}</Alert>}
      {secret && <SecretBox label={t("serviceDetail.newAgentApiKey")} value={secret} onClose={() => setSecret("")} />}

      <Tabs
        value={tab}
        onChange={(_, v: TabKey) => setParams(v === "overview" ? {} : { tab: v }, { replace: true })}
        variant="scrollable"
        scrollButtons={false}
        sx={{ borderBottom: 1, borderColor: "divider" }}
      >
        <Tab value="overview" label={t("serviceDetail.tabs.overview")} />
        <Tab value="metrics" label={t("serviceDetail.tabs.metrics")} />
        <Tab value="connections" label={t("serviceDetail.tabs.connections")} />
        <Tab value="descriptor" label={t("serviceDetail.tabs.descriptor")} />
      </Tabs>

      {tab === "overview" && (
        <Stack spacing={2}>
          <Card>
            <CardContent sx={{ "&:last-child": { pb: 2 } }}>
              <Stack divider={<Divider flexItem />} spacing={1.5}>
                <Prop label={t("serviceDetail.props.gatewayAddress")}>
                  <CopyField value={gateway_url} />
                </Prop>
                <Prop label={t("serviceDetail.props.visibility")}>
                  <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
                    <Switch
                      size="small"
                      checked={s.public}
                      disabled={!canManage || patch.isPending}
                      onChange={(e) => patch.mutate({ public: e.target.checked })}
                      slotProps={{ input: { "aria-label": t("serviceDetail.props.visibility") } }}
                    />
                    <Typography variant="body2" color="text.secondary">
                      {s.public ? t("serviceDetail.publicOn") : t("serviceDetail.publicOff")}
                    </Typography>
                  </Stack>
                </Prop>
                {s.type === "a2a" && (
                  <Prop label={t("serviceDetail.props.mcpExport")}>
                    <Stack spacing={0.5}>
                      <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
                        <Switch
                          size="small"
                          checked={s.mcp_export}
                          disabled={!canManage || patch.isPending}
                          onChange={(e) => patch.mutate({ mcp_export: e.target.checked })}
                          slotProps={{ input: { "aria-label": t("serviceDetail.props.mcpExport") } }}
                        />
                        <Typography variant="body2" color="text.secondary">
                          {s.mcp_export ? t("serviceDetail.mcpExportOn") : t("serviceDetail.mcpExportOff")}
                        </Typography>
                      </Stack>
                      {mcp_url && <CopyField value={mcp_url} />}
                    </Stack>
                  </Prop>
                )}
                <Prop label={t("serviceDetail.props.realUrl")}>
                  <CopyField value={s.base_url} />
                </Prop>
                <Prop label={t("serviceDetail.props.outboundCredential")}>
                  {has_outbound_auth ? t("serviceDetail.configured") : t("common.none")}
                </Prop>
                <Prop label={t("serviceDetail.props.lastSeen")}>
                  {s.last_seen_at ? <RelativeTime iso={s.last_seen_at} /> : t("common.empty")}
                </Prop>
                <Prop label={t("serviceDetail.props.description")}>{s.description || t("common.empty")}</Prop>
              </Stack>
            </CardContent>
          </Card>
          <ServiceHealthCard service={s} canManage={canManage} />
        </Stack>
      )}

      {tab === "metrics" && <ObservabilityDashboard scope={{ serviceId: s.id }} />}

      {tab === "connections" && <ServiceConnections serviceId={s.id} isAgent={s.type === "a2a"} />}

      {tab === "descriptor" && (
        <Stack spacing={2}>
          <Card>
            <CardContent sx={{ "&:last-child": { pb: 2 } }}>
              <Typography variant="subtitle2" color="text.secondary" gutterBottom>
                {t("serviceDetail.descriptorTitle", {
                  kind: descriptor?.kind ?? t("common.none"),
                  version: descriptor?.protocol_version ?? t("common.empty"),
                })}
              </Typography>
              <Capabilities detail={detail.data!} />
            </CardContent>
          </Card>
          <Accordion disableGutters variant="outlined">
            <AccordionSummary expandIcon={<ExpandMore />}>
              {t("serviceDetail.fullDescriptor", { count: history.length })}
            </AccordionSummary>
            <AccordionDetails>
              <Box
                component="pre"
                sx={{ m: 0, p: 1.5, maxHeight: 400, overflow: "auto", bgcolor: "action.hover", borderRadius: 1, fontSize: 12 }}
              >
                {JSON.stringify(descriptor?.body, null, 2)}
              </Box>
              <List dense>
                {history.map((h) => (
                  <ListItem key={h.id} disableGutters>
                    <ListItemText primary={formatDateTime(h.fetched_at)} secondary={h.hash.slice(0, 12)} />
                  </ListItem>
                ))}
              </List>
            </AccordionDetails>
          </Accordion>
        </Stack>
      )}
    </>
  );
}

function Prop({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Box sx={{ display: { sm: "grid" }, gridTemplateColumns: "200px 1fr", gap: 2, alignItems: "center" }}>
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Box sx={{ minWidth: 0, mt: { xs: 0.25, sm: 0 } }}>{children}</Box>
    </Box>
  );
}

/** Skills (A2A), tools (MCP) or operations (REST) from the descriptor summary. */
function Capabilities({ detail }: { detail: ServiceDetail }) {
  const { t } = useTranslation();
  const sum = detail.descriptor?.summary ?? {};
  const items: { key: string; primary: ReactNode; secondary?: string }[] = [
    ...(sum.skills ?? []).map((k) => ({ key: k.id, primary: k.name, secondary: k.description })),
    ...(sum.tools ?? []).map((tool) => ({
      key: tool.name,
      primary: <Typography variant="mono">{tool.name}</Typography>,
      secondary: tool.description,
    })),
    ...(sum.operations ?? []).map((o) => ({
      key: o.method + o.path,
      primary: (
        <Typography variant="mono">
          <Box component="span" sx={{ fontWeight: 700 }}>
            {o.method}
          </Box>{" "}
          {o.path}
        </Typography>
      ),
      secondary: o.summary,
    })),
  ];
  if (!items.length) return <Typography color="text.secondary">{t("serviceDetail.noCapabilities")}</Typography>;
  return (
    <List dense disablePadding>
      {items.map((i) => (
        <ListItem key={i.key} disableGutters>
          <ListItemText primary={i.primary} secondary={i.secondary} />
        </ListItem>
      ))}
    </List>
  );
}
