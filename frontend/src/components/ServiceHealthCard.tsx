import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Box,
  Button,
  IconButton,
  List,
  ListItem,
  ListItemIcon,
  ListItemText,
  Paper,
  Skeleton,
  Stack,
  Tooltip,
  Typography,
} from "@mui/material";
import EditIcon from "@mui/icons-material/EditOutlined";
import RefreshIcon from "@mui/icons-material/Refresh";
import OkIcon from "@mui/icons-material/CheckCircleOutlined";
import FailIcon from "@mui/icons-material/ErrorOutlineOutlined";
import { api, type Service, type ServiceHealth } from "../api";
import { formatDateTime, formatRelative } from "../i18n/format";
import { FilterChips, HealthChip, RelativeTime, useDialogs } from "../ui";
import { ErrorText, Section } from "./common";

type Range = "1h" | "24h" | "7d";

/** Health of a service: route, current status, availability over time and the latest checks. */
export function ServiceHealthCard({ service, canManage }: { service: Service; canManage: boolean }) {
  const { t, i18n } = useTranslation();
  const { prompt } = useDialogs();
  const qc = useQueryClient();
  const [range, setRange] = useState<Range>("24h");
  const health = useQuery({
    queryKey: ["service-health", service.id, range],
    queryFn: () => api.get<ServiceHealth>(`/api/v1/services/${service.id}/health?range=${range}`),
    refetchInterval: 15_000,
  });
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["service", service.id] });
    qc.invalidateQueries({ queryKey: ["service-health", service.id] });
    qc.invalidateQueries({ queryKey: ["services"] });
    qc.invalidateQueries({ queryKey: ["graph"] });
  };
  const setRoute = useMutation({
    mutationFn: (health_url: string) => api.patch(`/api/v1/services/${service.id}`, { health_url }),
    // The check runs in the background; look again shortly.
    onSuccess: () => {
      invalidate();
      setTimeout(invalidate, 1500);
    },
  });
  const checkNow = useMutation({
    mutationFn: () => api.post(`/api/v1/services/${service.id}/health/check`),
    onSuccess: invalidate,
  });

  const editRoute = async () => {
    const value = await prompt({
      title: t("health.editRoute"),
      label: t("health.route"),
      initial: service.health_url || "/healthz",
      confirmLabel: t("common.save"),
    });
    if (value !== null && value !== undefined) setRoute.mutate(value.trim());
  };

  const pct = (v: number) => new Intl.NumberFormat(i18n.language, { style: "percent", maximumFractionDigits: 2 }).format(v);
  const a = health.data?.availability;
  const available = service.health_status === "available";

  return (
    <Section
      title={t("health.title")}
      actions={
        <>
          <HealthChip health={service} />
          {canManage && (
            <Button
              size="small"
              startIcon={<RefreshIcon />}
              onClick={() => checkNow.mutate()}
              disabled={checkNow.isPending || !service.health_url}
            >
              {t("health.checkNow")}
            </Button>
          )}
        </>
      }
    >
      <Stack spacing={2}>
        <ErrorText error={setRoute.error ?? checkNow.error ?? health.error} />
        {!service.health_url ? (
          <Alert severity="error">{t("health.noRouteAlert")}</Alert>
        ) : (
          !available && (
            <Alert severity="error">{t("health.blockedAlert", { error: service.health_error || t("health.notChecked") })}</Alert>
          )
        )}

        <Box sx={{ display: { sm: "grid" }, gridTemplateColumns: "200px 1fr", gap: 2, alignItems: "center" }}>
          <Typography variant="body2" color="text.secondary">
            {t("health.route")}
          </Typography>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center", minWidth: 0 }}>
            <Typography variant="mono" sx={{ overflowWrap: "anywhere" }}>
              {health.data?.resolved_url || service.health_url || t("common.none")}
            </Typography>
            {canManage && (
              <IconButton size="small" aria-label={t("health.editRoute")} onClick={editRoute}>
                <EditIcon fontSize="small" />
              </IconButton>
            )}
          </Stack>
        </Box>
        {service.health_changed_at && (
          <Typography variant="body2" color="text.secondary">
            {t("health.since", {
              status: t(`health.${available ? "available" : "unavailable"}`),
              when: formatRelative(service.health_changed_at),
            })}
          </Typography>
        )}

        <Typography variant="subtitle2">{t("health.availability")}</Typography>
        <FilterChips<Range>
          label={t("health.availability")}
          value={range}
          onChange={setRange}
          options={[
            { value: "1h", label: "1h" },
            { value: "24h", label: "24h" },
            { value: "7d", label: "7d" },
          ]}
        />
        {health.isLoading ? (
          <Skeleton variant="rounded" height={120} />
        ) : a && a.checks > 0 ? (
          <>
            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", md: "repeat(4, 1fr)" }, gap: 1 }}>
              <Tile
                label={t("health.uptime")}
                value={a.uptime === null ? "-" : pct(a.uptime)}
                tone={a.uptime !== null && a.uptime < 0.99 ? "error" : undefined}
              />
              <Tile label={t("health.checks")} value={String(a.checks)} />
              <Tile label={t("health.failures")} value={String(a.failures)} tone={a.failures ? "error" : undefined} />
              <Tile label={t("health.latencyP95")} value={t("calls.latency", { value: Math.round(a.latency_p95_ms) })} />
            </Box>
            <UptimeBar series={a.series} />
          </>
        ) : (
          <Typography variant="body2" color="text.secondary">
            {t("health.noChecks")}
          </Typography>
        )}

        {!!health.data?.recent.length && (
          <>
            <Typography variant="subtitle2">{t("health.recent")}</Typography>
            <List dense disablePadding>
              {health.data.recent.slice(0, 10).map((c) => (
                <ListItem key={c.id} disableGutters>
                  <ListItemIcon sx={{ minWidth: 32 }}>
                    {c.ok ? <OkIcon color="success" fontSize="small" /> : <FailIcon color="error" fontSize="small" />}
                  </ListItemIcon>
                  <ListItemText
                    primary={
                      <>
                        {c.ok ? t("health.ok") : t("health.fail")}
                        {c.status_code ? ` · ${c.status_code}` : ""} · {t("calls.latency", { value: c.latency_ms })}
                      </>
                    }
                    secondary={c.error || undefined}
                    slotProps={{ secondary: { sx: { overflowWrap: "anywhere" } } }}
                  />
                  <Typography variant="caption" color="text.secondary" sx={{ ml: 1, flexShrink: 0 }}>
                    <RelativeTime iso={c.checked_at} />
                  </Typography>
                </ListItem>
              ))}
            </List>
          </>
        )}
      </Stack>
    </Section>
  );
}

function Tile({ label, value, tone }: { label: string; value: string; tone?: "error" }) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, minWidth: 0 }}>
      <Typography variant="caption" color="text.secondary" noWrap component="div">
        {label}
      </Typography>
      <Typography variant="h3" component="div" sx={{ mt: 0.25, color: tone === "error" ? "error.main" : undefined }}>
        {value}
      </Typography>
    </Paper>
  );
}

/** One bar per bucket: green when every check passed, red when any failed, grey without checks. */
function UptimeBar({ series }: { series: ServiceHealth["availability"]["series"] }) {
  const { t, i18n } = useTranslation();
  const pct = (v: number) => new Intl.NumberFormat(i18n.language, { style: "percent", maximumFractionDigits: 1 }).format(v);
  return (
    <Box role="img" aria-label={t("health.uptimeBar")} sx={{ display: "flex", gap: "2px", height: 28, alignItems: "stretch" }}>
      {series.map((p) => {
        const color =
          p.uptime === null
            ? "action.disabledBackground"
            : p.uptime === 1
              ? "success.main"
              : p.uptime >= 0.5
                ? "warning.main"
                : "error.main";
        return (
          <Tooltip
            key={p.t}
            enterTouchDelay={0}
            title={`${formatDateTime(p.t)} · ${p.uptime === null ? t("health.noData") : `${pct(p.uptime)} (${p.checks - p.failures}/${p.checks})`}`}
          >
            <Box sx={{ flex: 1, minWidth: "1px", borderRadius: 0.5, bgcolor: color }} />
          </Tooltip>
        );
      })}
    </Box>
  );
}
