import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Stack } from "@mui/material";
import BlockIcon from "@mui/icons-material/Block";
import { api, type CallLog } from "../api";
import { ResponsiveSheet } from "../ui";
import { CallsList } from "./CallsList";

/** Latest calls on one connection, with a button to disable it. */
export function ConnectionCallsSheet({
  connectionId,
  title,
  onClose,
}: {
  connectionId: string | null;
  title: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const calls = useQuery({
    queryKey: ["calls", connectionId],
    queryFn: () => api.get<CallLog[]>(`/api/v1/calls?connection_id=${connectionId}&limit=20`),
    enabled: !!connectionId,
  });
  const disable = useMutation({
    mutationFn: () => api.patch(`/api/v1/connections/${connectionId}`, { status: "inactive" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["graph"] });
      qc.invalidateQueries({ queryKey: ["connections"] });
      onClose();
    },
  });
  return (
    <ResponsiveSheet open={!!connectionId} onClose={onClose} title={title}>
      <Stack spacing={2}>
        <CallsList calls={calls.data} loading={calls.isLoading} layout="cards" />
        <Button variant="outlined" color="error" startIcon={<BlockIcon />} onClick={() => disable.mutate()} disabled={disable.isPending}>
          {t("agentGraph.disableConnection")}
        </Button>
      </Stack>
    </ResponsiveSheet>
  );
}
