import { Box, Chip, Stack, Tooltip, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { formatDateTime, formatRelative } from "../i18n/format";

export type HealthStatus = "available" | "unavailable";

export interface HealthInfo {
  health_status?: string;
  health_error?: string;
  health_checked_at?: string | null;
  health_url?: string;
}

/**
 * Health of a service: green "available" or red "unavailable". The tooltip
 * explains why: the last check, its error and the health route.
 */
export function HealthChip({ health, dense = false }: { health: HealthInfo; dense?: boolean }) {
  const { t } = useTranslation();
  const available = health.health_status === "available";
  const tone = available ? "success" : "error";
  const noRoute = health.health_url === "" || health.health_error === "no health route configured";
  const tip = (
    <Stack spacing={0.25} sx={{ py: 0.25 }}>
      <Typography variant="caption" sx={{ fontWeight: 600 }}>
        {available ? t("health.tipAvailable") : t("health.tipUnavailable")}
      </Typography>
      {!available && (
        <Typography variant="caption">{noRoute ? t("health.noRoute") : health.health_error || t("health.notChecked")}</Typography>
      )}
      {health.health_checked_at ? (
        <Typography variant="caption">
          {t("health.lastCheck", {
            when: formatRelative(health.health_checked_at),
            at: formatDateTime(health.health_checked_at),
          })}
        </Typography>
      ) : (
        <Typography variant="caption">{t("health.notChecked")}</Typography>
      )}
      {health.health_url && (
        <Typography variant="caption" sx={{ fontFamily: "monospace", overflowWrap: "anywhere" }}>
          {health.health_url}
        </Typography>
      )}
    </Stack>
  );
  return (
    <Tooltip title={tip} arrow enterTouchDelay={0} leaveTouchDelay={4000}>
      <Chip
        size="small"
        tabIndex={0}
        aria-label={`${t("health.label")}: ${t(`health.${available ? "available" : "unavailable"}`)}`}
        icon={<Box component="span" sx={{ width: 6, height: 6, borderRadius: "50%", bgcolor: `${tone}.main`, flexShrink: 0 }} />}
        label={t(`health.${available ? "available" : "unavailable"}`)}
        sx={[
          {
            bgcolor: `${tone}.light`,
            color: `${tone}.dark`,
            height: dense ? 18 : 22,
            fontSize: dense ? 11 : 12,
            fontWeight: 500,
            "& .MuiChip-icon": { ml: 1, mr: -0.25 },
            "& .MuiChip-label": dense ? { px: 0.75 } : {},
          },
          (theme) => theme.applyStyles("dark", { color: `${tone}.main` }),
        ]}
      />
    </Tooltip>
  );
}
