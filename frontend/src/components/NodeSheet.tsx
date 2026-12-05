import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button, Stack, Typography } from "@mui/material";
import OpenIcon from "@mui/icons-material/OpenInNew";
import { useNavigate } from "react-router";
import type { GraphNodeDTO } from "../api";
import { HealthChip, ResponsiveSheet, StatusChip, TypeChip } from "../ui";

/** Details of a tapped graph node, with a link to the service and extra actions. */
export function NodeSheet({
  node,
  onClose,
  connectionStatus,
  children,
}: {
  node: GraphNodeDTO | null;
  onClose: () => void;
  /** Status of the connection between this node and the agent, when there is one. */
  connectionStatus?: string;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const d = node?.data;
  return (
    <ResponsiveSheet open={!!node} onClose={onClose} title={d ? d.name || d.alias : ""}>
      {d && (
        <Stack spacing={2}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap", rowGap: 0.5 }}>
            <Typography variant="mono" color="text.secondary">
              {d.namespace}/{d.alias}
            </Typography>
            <TypeChip type={d.type} />
            <StatusChip status={d.status} />
            {d.kind === "service" && d.health && (
              <HealthChip health={{ health_status: d.health, health_error: d.health_error, health_checked_at: d.health_checked_at }} />
            )}
          </Stack>
          {connectionStatus && (
            <Typography variant="body2" color="text.secondary">
              {t("graph.connection")}: {connectionStatus === "available" ? t("graph.notConnected") : t(`status.${connectionStatus}` as "status.active")}
            </Typography>
          )}
          {children}
          {d.kind === "service" && (
            <Button
              variant="outlined"
              startIcon={<OpenIcon />}
              onClick={() => {
                onClose();
                navigate(`/services/${d.entity_id}`);
              }}
            >
              {t("graph.openService")}
            </Button>
          )}
        </Stack>
      )}
    </ResponsiveSheet>
  );
}
