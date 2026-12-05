import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Alert, Box, Divider, Stack, Typography } from "@mui/material";
import { api, ref, type CallLog, type Client, type Service } from "../api";
import { formatDateTime } from "../i18n/format";
import { CopyField, RelativeTime, ResponsiveSheet, TypeChip } from "../ui";
import { StatusCode } from "./StatusCode";

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Box>
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Box sx={{ mt: 0.25, minWidth: 0 }}>{children}</Box>
    </Box>
  );
}

/** Everything the gateway logged about one call. */
export function CallDetailSheet({ call, onClose }: { call: CallLog | null; onClose: () => void }) {
  const { t } = useTranslation();
  const services = useQuery({
    queryKey: ["services", ""],
    queryFn: () => api.get<Service[]>("/api/v1/services"),
    enabled: !!call,
  });
  const clients = useQuery({
    queryKey: ["clients"],
    queryFn: () => api.get<Client[]>("/api/v1/clients"),
    enabled: !!call && call.consumer_kind === "client",
  });
  const serviceName = (id: string) => {
    const s = services.data?.find((x) => x.id === id);
    return s ? ref(s) : id;
  };
  const consumer = !call
    ? ""
    : call.consumer_kind === "client"
      ? (() => {
          const c = clients.data?.find((x) => x.id === call.consumer_id);
          return c ? t("connections.clientLabel", { ref: ref(c) }) : call.consumer_id;
        })()
      : serviceName(call.consumer_id);

  return (
    <ResponsiveSheet open={!!call} onClose={onClose} title={t("calls.detail")}>
      {call && (
        <Stack spacing={1.5} divider={<Divider flexItem />}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <Typography variant="mono" sx={{ fontWeight: 600, flexGrow: 1, overflowWrap: "anywhere" }}>
              {call.method}
            </Typography>
            <TypeChip type={call.protocol} />
            <StatusCode code={call.status_code} />
          </Stack>
          {call.error && <Alert severity="error">{call.error}</Alert>}
          <Row label={t("calls.columns.when")}>
            <Typography variant="body2">
              {formatDateTime(call.created_at)} · <RelativeTime iso={call.created_at} />
            </Typography>
          </Row>
          <Row label={t("calls.columns.latency")}>
            <Typography variant="body2">{t("calls.latency", { value: call.latency_ms })}</Typography>
          </Row>
          <Row label={t("calls.consumer")}>
            <Typography variant="body2">{consumer}</Typography>
          </Row>
          <Row label={t("calls.target")}>
            <Typography variant="body2">{serviceName(call.target_service_id)}</Typography>
          </Row>
          {call.task_id && (
            <Row label={t("calls.taskId")}>
              <CopyField value={call.task_id} />
            </Row>
          )}
          {call.connection_id && (
            <Row label={t("calls.connectionId")}>
              <CopyField value={call.connection_id} />
            </Row>
          )}
        </Stack>
      )}
    </ResponsiveSheet>
  );
}
