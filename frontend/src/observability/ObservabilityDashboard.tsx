import { useMemo, useState, type ReactNode } from "react";
import { Link as RouterLink } from "react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
  Box,
  Card,
  CardContent,
  FormControlLabel,
  Link,
  LinearProgress,
  MenuItem,
  Paper,
  Stack,
  Switch,
  TextField,
  Typography,
} from "@mui/material";
import TrendingUp from "@mui/icons-material/TrendingUp";
import TrendingDown from "@mui/icons-material/TrendingDown";
import { api, ref, type Client, type Service } from "../api";
import { ErrorText } from "../components/common";
import { DataList, EmptyState, FilterChips, HealthChip, RelativeTime, TypeChip } from "../ui";
import { LiveSparkline, TimeSeriesChart, useSeriesColor } from "./TimeSeriesChart";
import { useLive } from "./useLive";
import { delta, fmtBytes, fmtCount, fmtMs, fmtPercent, fmtRate } from "./format";
import {
  STATS_RANGES,
  statsQuery,
  type ConnectionStats,
  type LiveRate,
  type LiveResponse,
  type MethodStats,
  type ServiceStats,
  type StatsRange,
  type StatsResponse,
  type StatsScope,
} from "./types";

const REFRESH_MS = 10_000;

/**
 * Observability for the whole gateway or one service: live rate, totals with
 * trends, throughput and latency over time, status codes and breakdowns by
 * service, connection and method. Refreshes itself while auto-refresh is on.
 */
export function ObservabilityDashboard({
  scope: fixedScope,
  showServiceFilter = false,
}: {
  scope?: StatsScope;
  showServiceFilter?: boolean;
}) {
  const { t } = useTranslation();
  const [range, setRange] = useState<StatsRange>("1h");
  const [serviceId, setServiceId] = useState("");
  const [auto, setAuto] = useState(true);
  const scope: StatsScope = { ...fixedScope, ...(serviceId ? { serviceId } : {}) };

  const stats = useQuery({
    queryKey: ["stats", range, scope],
    queryFn: () => api.get<StatsResponse>(statsQuery(range, scope)),
    refetchInterval: auto ? REFRESH_MS : false,
    placeholderData: keepPreviousData,
  });
  const live = useLive(auto);
  const services = useQuery({ queryKey: ["services", ""], queryFn: () => api.get<Service[]>("/api/v1/services") });
  const clients = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Client[]>("/api/v1/clients") });

  const names = useMemo(() => {
    const m = new Map<string, { label: string; service?: Service }>();
    services.data?.forEach((s) => m.set(s.id, { label: ref(s), service: s }));
    clients.data?.forEach((c) => m.set(c.id, { label: ref(c) }));
    return m;
  }, [services.data, clients.data]);
  const nameOf = (id: string) => names.get(id)?.label ?? id.slice(0, 8);

  const liveRate: LiveRate | undefined = live.data
    ? scope.connectionId
      ? live.data.connections[scope.connectionId]
      : scope.serviceId
        ? live.data.services[scope.serviceId]
        : live.data.all
    : undefined;

  const d = stats.data;
  return (
    <Stack spacing={2}>
      <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ alignItems: { sm: "center" } }}>
        <Box sx={{ minWidth: 0, flexShrink: 1 }}>
          <FilterChips<StatsRange>
            label={t("observability.range")}
            value={range}
            onChange={setRange}
            options={STATS_RANGES.map((r) => ({ value: r, label: t(`observability.ranges.${r}`) }))}
          />
        </Box>
        {showServiceFilter && (
          <TextField
            select
            size="small"
            label={t("observability.service")}
            value={serviceId}
            onChange={(e) => setServiceId(e.target.value)}
            sx={{ minWidth: 200, mb: { sm: 1.5 } }}
            slotProps={{ inputLabel: { shrink: true }, select: { displayEmpty: true } }}
          >
            <MenuItem value="">{t("observability.allServices")}</MenuItem>
            {services.data?.map((s) => (
              <MenuItem key={s.id} value={s.id}>
                {ref(s)}
              </MenuItem>
            ))}
          </TextField>
        )}
        <FormControlLabel
          sx={{ mb: { sm: 1.5 }, ml: { sm: "auto" } }}
          control={<Switch checked={auto} onChange={(e) => setAuto(e.target.checked)} />}
          label={t("observability.autoRefresh")}
        />
      </Stack>

      <ErrorText error={stats.error} />
      <Box sx={{ height: 2 }}>{stats.isFetching && <LinearProgress sx={{ height: 2 }} />}</Box>

      <LiveCard rate={liveRate} series={!scope.serviceId && !scope.connectionId ? live.data?.all.series : undefined} />

      {d && (
        <Box sx={{ opacity: stats.isPlaceholderData ? 0.6 : 1, transition: "opacity .2s" }}>
          <Stack spacing={2}>
            <Kpis stats={d} />
            <ChartCard
              title={t("observability.throughput")}
              subtitle={t("observability.throughputHint", { bucket: bucketLabel(d.bucket_seconds, t) })}
            >
              <TimeSeriesChart
                kind="bars"
                label={t("observability.throughput")}
                times={d.series.map((p) => p.t)}
                bucketSeconds={d.bucket_seconds}
                format={fmtCount}
                series={[
                  {
                    key: "ok",
                    label: t("observability.succeeded"),
                    color: "s1",
                    values: d.series.map((p) => p.calls - p.errors),
                  },
                  { key: "err", label: t("observability.failed"), color: "critical", values: d.series.map((p) => p.errors) },
                ]}
                extra={(i) => [{ label: t("observability.perSecond"), value: fmtRate(d.series[i].rps) }]}
              />
            </ChartCard>
            <ChartCard title={t("observability.latency")} subtitle={t("observability.latencyHint")}>
              <TimeSeriesChart
                kind="lines"
                label={t("observability.latency")}
                times={d.series.map((p) => p.t)}
                bucketSeconds={d.bucket_seconds}
                format={fmtMs}
                series={(["p50", "p95", "p99"] as const).map((k, i) => ({
                  key: k,
                  label: k,
                  color: (["s1", "s2", "s3"] as const)[i],
                  values: d.series.map((p) => (p.calls ? p.latency_ms[k] : null)),
                }))}
              />
            </ChartCard>
            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", lg: "1fr 2fr" }, gap: 2, alignItems: "start" }}>
              <ChartCard title={t("observability.statusCodes")}>
                <StatusCodes stats={d} />
              </ChartCard>
              <ChartCard title={t("observability.byMethod")}>
                <MethodTable rows={d.by_method} />
              </ChartCard>
            </Box>
            {!scope.serviceId && (
              <ChartCard title={t("observability.byService")}>
                <ServiceTable rows={d.by_service} live={live.data} names={names} />
              </ChartCard>
            )}
            {!scope.connectionId && (
              <ChartCard title={t("observability.byConnection")}>
                <ConnectionTable rows={d.by_connection} live={live.data} nameOf={nameOf} />
              </ChartCard>
            )}
          </Stack>
        </Box>
      )}
    </Stack>
  );
}

function bucketLabel(s: number, t: TFunction) {
  if (s % 3600 === 0) return t("observability.bucketHours", { count: s / 3600 });
  if (s % 60 === 0) return t("observability.bucketMinutes", { count: s / 60 });
  return t("observability.bucketSeconds", { count: s });
}

function ChartCard({ title, subtitle, children }: { title: string; subtitle?: string; children: ReactNode }) {
  return (
    <Card component="section">
      <CardContent sx={{ p: { xs: 2, md: 2.5 }, "&:last-child": { pb: { xs: 2, md: 2.5 } } }}>
        <Typography variant="h3" component="h2">
          {title}
        </Typography>
        {subtitle && (
          <Typography variant="caption" color="text.secondary" component="p">
            {subtitle}
          </Typography>
        )}
        <Box sx={{ mt: 1.5 }}>{children}</Box>
      </CardContent>
    </Card>
  );
}

function LiveCard({ rate, series }: { rate?: LiveRate; series?: number[] }) {
  const { t } = useTranslation();
  const r = rate ?? { rps_10s: 0, rps_60s: 0, peak_rps: 0, calls_60s: 0, errors_60s: 0, inflight: 0 };
  return (
    <Paper variant="outlined" sx={{ p: 1.5 }}>
      <Stack direction="row" spacing={1} sx={{ alignItems: "center", mb: 1 }}>
        <Box
          sx={{
            width: 8,
            height: 8,
            borderRadius: "50%",
            bgcolor: r.calls_60s || r.inflight ? "success.main" : "text.disabled",
            animation: r.calls_60s || r.inflight ? "pulse 1.6s ease-in-out infinite" : "none",
            "@keyframes pulse": { "50%": { opacity: 0.35 } },
            "@media (prefers-reduced-motion: reduce)": { animation: "none" },
          }}
        />
        <Typography variant="subtitle2">{t("observability.live")}</Typography>
        <Typography variant="caption" color="text.secondary">
          {t("observability.liveHint")}
        </Typography>
      </Stack>
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", sm: "repeat(4, 1fr)" }, gap: 1.5 }}>
        <Figure label={t("observability.rpsNow")} value={fmtRate(r.rps_10s)} />
        <Figure label={t("observability.peakSecond")} value={fmtCount(r.peak_rps)} />
        <Figure label={t("observability.inflight")} value={fmtCount(r.inflight)} />
        <Figure
          label={t("observability.errorsMinute")}
          value={`${fmtCount(r.errors_60s)} / ${fmtCount(r.calls_60s)}`}
          tone={r.errors_60s ? "error" : undefined}
        />
      </Box>
      {series && (
        <Box sx={{ mt: 1.5, color: "text.secondary" }}>
          <LiveSparkline values={series} label={t("observability.sparkline")} />
        </Box>
      )}
    </Paper>
  );
}

function Figure({ label, value, tone }: { label: string; value: string; tone?: "error" }) {
  return (
    <Box sx={{ minWidth: 0 }}>
      <Typography variant="caption" color="text.secondary" noWrap component="div">
        {label}
      </Typography>
      <Typography variant="h3" component="div" sx={{ color: tone === "error" ? "error.main" : undefined }}>
        {value}
      </Typography>
    </Box>
  );
}

/** Trend against the previous window. `goodWhenUp` decides whether a rise reads as good. */
function Trend({ cur, prev, goodWhenUp }: { cur: number; prev: number; goodWhenUp: boolean }) {
  const { t } = useTranslation();
  const dlt = delta(cur, prev);
  if (dlt === null || Math.abs(dlt) < 0.005) return null;
  const up = dlt > 0;
  const good = up === goodWhenUp;
  const Icon = up ? TrendingUp : TrendingDown;
  return (
    <Stack
      direction="row"
      spacing={0.25}
      sx={{ alignItems: "center", color: good ? "success.dark" : "error.main" }}
      title={t("observability.vsPrevious")}
    >
      <Icon sx={{ fontSize: 14 }} />
      <Typography variant="caption" sx={{ fontWeight: 600 }}>
        {up ? "+" : ""}
        {fmtPercent(dlt)}
      </Typography>
    </Stack>
  );
}

function Kpi({
  label,
  value,
  sub,
  trend,
  tone,
}: {
  label: string;
  value: string;
  sub?: string;
  trend?: ReactNode;
  tone?: "error";
}) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, minWidth: 0 }}>
      <Typography variant="caption" color="text.secondary" noWrap component="div">
        {label}
      </Typography>
      <Typography variant="h3" component="div" sx={{ mt: 0.25, color: tone === "error" ? "error.main" : undefined }}>
        {value}
      </Typography>
      <Stack direction="row" spacing={1} sx={{ alignItems: "center", minHeight: 18, flexWrap: "wrap", rowGap: 0.25 }}>
        {sub && (
          <Typography variant="caption" color="text.secondary">
            {sub}
          </Typography>
        )}
        {trend}
      </Stack>
    </Paper>
  );
}

function Kpis({ stats }: { stats: StatsResponse }) {
  const { t } = useTranslation();
  const s = stats.summary;
  const p = stats.previous;
  return (
    <Box
      role="group"
      aria-label={t("observability.summary")}
      sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", md: "repeat(4, 1fr)" }, gap: 1 }}
    >
      <Kpi label={t("observability.calls")} value={fmtCount(s.calls)} trend={<Trend cur={s.calls} prev={p.calls} goodWhenUp />} />
      <Kpi
        label={t("observability.rpsAvg")}
        value={fmtRate(s.rps_avg)}
        sub={t("observability.peak", { value: fmtCount(s.rps_peak) })}
      />
      <Kpi
        label={t("observability.errorRate")}
        value={fmtPercent(s.error_rate)}
        tone={s.error_rate > 0.05 ? "error" : undefined}
        sub={t("observability.errorsCount", { count: s.errors, server: s.server_errors })}
        trend={<Trend cur={s.error_rate} prev={p.error_rate} goodWhenUp={false} />}
      />
      <Kpi
        label={t("observability.p50")}
        value={fmtMs(s.latency_ms.p50)}
        sub={t("observability.avg", { value: fmtMs(s.latency_ms.avg) })}
      />
      <Kpi
        label={t("observability.p95")}
        value={fmtMs(s.latency_ms.p95)}
        trend={<Trend cur={s.latency_ms.p95} prev={p.latency_ms.p95} goodWhenUp={false} />}
      />
      <Kpi
        label={t("observability.p99")}
        value={fmtMs(s.latency_ms.p99)}
        sub={t("observability.max", { value: fmtMs(s.latency_ms.max) })}
      />
      <Kpi label={t("observability.ttfb")} value={fmtMs(s.ttfb_p95_ms)} />
      <Kpi
        label={t("observability.traffic")}
        value={fmtBytes(s.bytes_in + s.bytes_out)}
        sub={t("observability.inOut", { in: fmtBytes(s.bytes_in), out: fmtBytes(s.bytes_out) })}
      />
    </Box>
  );
}

function StatusCodes({ stats }: { stats: StatsResponse }) {
  const { t } = useTranslation();
  const color = useSeriesColor();
  const rows = stats.status_codes;
  const total = rows.reduce((a, r) => a + r.calls, 0);
  if (!rows.length) return <EmptyState title={t("observability.noCalls")} />;
  const max = Math.max(...rows.map((r) => r.calls));
  return (
    <Stack spacing={1}>
      {rows.map((r) => {
        const failed = r.upstream_error || r.code >= 400;
        const label = r.upstream_error ? t("observability.upstreamError", { code: r.code }) : String(r.code);
        return (
          <Box key={`${r.code}-${r.upstream_error}`}>
            <Stack direction="row" sx={{ justifyContent: "space-between" }}>
              <Typography variant="mono">{label}</Typography>
              <Typography variant="body2" sx={{ fontVariantNumeric: "tabular-nums" }}>
                {fmtCount(r.calls)} · {fmtPercent(r.calls / total)}
              </Typography>
            </Stack>
            <Box sx={{ mt: 0.5, height: 6, borderRadius: 1, bgcolor: "action.hover" }}>
              <Box
                sx={{
                  height: 6,
                  borderRadius: 1,
                  width: `${Math.max(2, (r.calls / max) * 100)}%`,
                  bgcolor: failed ? color("critical") : color("s1"),
                }}
              />
            </Box>
          </Box>
        );
      })}
    </Stack>
  );
}

const mono = (s: string) => <Typography variant="mono">{s}</Typography>;

function MethodTable({ rows }: { rows: MethodStats[] }) {
  const { t } = useTranslation();
  return (
    <DataList
      label={t("observability.byMethod")}
      rows={rows}
      rowKey={(r) => r.protocol + r.method}
      columns={[
        { key: "method", header: t("observability.cols.method"), render: (r) => mono(r.method || "-") },
        { key: "protocol", header: t("observability.cols.protocol"), render: (r) => <TypeChip type={r.protocol} /> },
        { key: "calls", header: t("observability.cols.calls"), align: "right", render: (r) => fmtCount(r.calls) },
        { key: "err", header: t("observability.cols.errorRate"), align: "right", render: (r) => <ErrRate v={r.error_rate} /> },
        { key: "p95", header: "p95", align: "right", render: (r) => fmtMs(r.latency_ms.p95) },
      ]}
      card={(r) => ({
        title: mono(r.method || "-"),
        trailing: <TypeChip type={r.protocol} />,
        meta: <GroupMeta g={r} />,
      })}
      empty={<EmptyState title={t("observability.noCalls")} />}
    />
  );
}

function ErrRate({ v }: { v: number }) {
  return (
    <Typography variant="body2" component="span" sx={{ color: v > 0.05 ? "error.main" : undefined }}>
      {fmtPercent(v)}
    </Typography>
  );
}

function GroupMeta({ g, rps }: { g: ServiceStats | ConnectionStats | MethodStats; rps?: number }) {
  const { t } = useTranslation();
  return (
    <>
      <span>{t("observability.callsN", { count: g.calls, formatted: fmtCount(g.calls) })}</span>
      <span>{t("observability.errorShort", { value: fmtPercent(g.error_rate) })}</span>
      <span>p95 {fmtMs(g.latency_ms.p95)}</span>
      {rps !== undefined && <span>{t("observability.nowRps", { value: fmtRate(rps) })}</span>}
    </>
  );
}

function ServiceTable({
  rows,
  live,
  names,
}: {
  rows: ServiceStats[];
  live?: LiveResponse;
  names: Map<string, { label: string; service?: Service }>;
}) {
  const { t } = useTranslation();
  const nowRps = (id: string) => live?.services[id]?.rps_10s ?? 0;
  return (
    <DataList
      label={t("observability.byService")}
      rows={rows}
      rowKey={(r) => r.service_id}
      href={(r) => `/services/${r.service_id}?tab=metrics`}
      columns={[
        {
          key: "svc",
          header: t("observability.cols.service"),
          render: (r) => {
            const svc = names.get(r.service_id)?.service;
            return (
              <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
                {mono(names.get(r.service_id)?.label ?? r.service_id.slice(0, 8))}
                {svc && <TypeChip type={svc.type} />}
              </Stack>
            );
          },
        },
        {
          key: "health",
          header: t("observability.cols.health"),
          render: (r) => {
            const svc = names.get(r.service_id)?.service;
            return svc ? <HealthChip health={svc} /> : null;
          },
        },
        { key: "calls", header: t("observability.cols.calls"), align: "right", render: (r) => fmtCount(r.calls) },
        { key: "rps", header: t("observability.cols.rps"), align: "right", render: (r) => fmtRate(r.rps) },
        { key: "now", header: t("observability.cols.now"), align: "right", render: (r) => fmtRate(nowRps(r.service_id)) },
        { key: "err", header: t("observability.cols.errorRate"), align: "right", render: (r) => <ErrRate v={r.error_rate} /> },
        { key: "p50", header: "p50", align: "right", render: (r) => fmtMs(r.latency_ms.p50) },
        { key: "p95", header: "p95", align: "right", render: (r) => fmtMs(r.latency_ms.p95) },
        { key: "p99", header: "p99", align: "right", render: (r) => fmtMs(r.latency_ms.p99) },
      ]}
      card={(r) => {
        const svc = names.get(r.service_id)?.service;
        return {
          title: mono(names.get(r.service_id)?.label ?? r.service_id.slice(0, 8)),
          trailing: svc ? <HealthChip health={svc} /> : undefined,
          meta: <GroupMeta g={r} rps={nowRps(r.service_id)} />,
        };
      }}
      empty={<EmptyState title={t("observability.noCalls")} />}
    />
  );
}

function ConnectionTable({
  rows,
  live,
  nameOf,
}: {
  rows: ConnectionStats[];
  live?: LiveResponse;
  nameOf: (id: string) => string;
}) {
  const { t } = useTranslation();
  const nowRps = (id: string) => live?.connections[id]?.rps_10s ?? 0;
  const pair = (r: ConnectionStats) => (
    <Typography variant="mono" component="span">
      {nameOf(r.consumer_id)} →{" "}
      <Link
        component={RouterLink}
        to={`/services/${r.target_service_id}?tab=metrics`}
        underline="hover"
        onClick={(e) => e.stopPropagation()}
      >
        {nameOf(r.target_service_id)}
      </Link>
    </Typography>
  );
  return (
    <DataList
      label={t("observability.byConnection")}
      rows={rows}
      rowKey={(r) => r.connection_id}
      columns={[
        { key: "pair", header: t("observability.cols.connection"), render: pair },
        { key: "calls", header: t("observability.cols.calls"), align: "right", render: (r) => fmtCount(r.calls) },
        { key: "rps", header: t("observability.cols.rps"), align: "right", render: (r) => fmtRate(r.rps) },
        { key: "now", header: t("observability.cols.now"), align: "right", render: (r) => fmtRate(nowRps(r.connection_id)) },
        { key: "err", header: t("observability.cols.errorRate"), align: "right", render: (r) => <ErrRate v={r.error_rate} /> },
        { key: "p95", header: "p95", align: "right", render: (r) => fmtMs(r.latency_ms.p95) },
        { key: "p99", header: "p99", align: "right", render: (r) => fmtMs(r.latency_ms.p99) },
        { key: "last", header: t("observability.cols.lastCall"), render: (r) => <RelativeTime iso={r.last_call_at} /> },
      ]}
      card={(r) => ({ title: pair(r), meta: <GroupMeta g={r} rps={nowRps(r.connection_id)} /> })}
      empty={<EmptyState title={t("observability.noCalls")} />}
    />
  );
}
