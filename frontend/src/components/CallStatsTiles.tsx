import { useTranslation } from "react-i18next";
import { Box, Paper, Typography } from "@mui/material";
import type { CallLog } from "../api";
import { callStats } from "./callStats";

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

/** Totals for the calls currently loaded: count, failures and latency. */
export function CallStatsTiles({ calls }: { calls: CallLog[] }) {
  const { t, i18n } = useTranslation();
  const s = callStats(calls);
  const pct = new Intl.NumberFormat(i18n.language, { style: "percent", maximumFractionDigits: 1 }).format(s.errorRate);
  return (
    <Box
      role="group"
      aria-label={t("calls.stats.label")}
      sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", md: "repeat(4, 1fr)" }, gap: 1 }}
    >
      <Tile label={t("calls.stats.total")} value={String(s.total)} />
      <Tile label={t("calls.stats.errors")} value={`${s.errors} · ${pct}`} tone={s.errors ? "error" : undefined} />
      <Tile label={t("calls.stats.p50")} value={t("calls.latency", { value: s.p50 })} />
      <Tile label={t("calls.stats.p95")} value={t("calls.latency", { value: s.p95 })} />
    </Box>
  );
}
