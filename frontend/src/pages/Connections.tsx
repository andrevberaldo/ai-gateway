import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, ListSubheader, MenuItem, Stack, TextField } from "@mui/material";
import AddIcon from "@mui/icons-material/Add";
import BlockIcon from "@mui/icons-material/Block";
import CheckIcon from "@mui/icons-material/CheckCircleOutlineOutlined";
import DeleteIcon from "@mui/icons-material/DeleteOutlined";
import { api, ref, type Client, type Connection, type Service } from "../api";
import { ErrorText } from "../components/common";
import {
  DataList,
  EmptyState,
  FilterChips,
  PageHeader,
  PrimaryAction,
  RelativeTime,
  ResponsiveSheet,
  StatusChip,
  useDialogs,
} from "../ui";

type StatusFilter = "" | Connection["status"];

export function ConnectionsPage() {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const conns = useQuery({ queryKey: ["connections"], queryFn: () => api.get<Connection[]>("/api/v1/connections") });
  const services = useQuery({ queryKey: ["services", ""], queryFn: () => api.get<Service[]>("/api/v1/services") });
  const clients = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Client[]>("/api/v1/clients") });
  const [status, setStatus] = useState<StatusFilter>("");
  const [adding, setAdding] = useState(false);

  const byId = new Map<string, string>();
  services.data?.forEach((s) => byId.set(`service:${s.id}`, t("connections.serviceLabel", { ref: ref(s), type: t(`types.${s.type}`) })));
  clients.data?.forEach((c) => byId.set(`client:${c.id}`, t("connections.clientLabel", { ref: ref(c) })));
  const consumerOf = (c: Connection) => byId.get(`${c.consumer_kind}:${c.consumer_id}`) ?? c.consumer_id;
  const targetOf = (c: Connection) => byId.get(`service:${c.target_service_id}`) ?? c.target_service_id;
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["connections"] });
    qc.invalidateQueries({ queryKey: ["graph"] });
  };

  const toggle = useMutation({
    mutationFn: (c: Connection) =>
      api.patch(`/api/v1/connections/${c.id}`, { status: c.status === "active" ? "inactive" : "active" }),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/v1/connections/${id}`), onSuccess: invalidate });

  const actions = (c: Connection) => [
    c.status === "active"
      ? { label: t("common.disable"), icon: <BlockIcon fontSize="small" />, onClick: () => toggle.mutate(c) }
      : { label: t("common.enable"), icon: <CheckIcon fontSize="small" />, onClick: () => toggle.mutate(c) },
    {
      label: t("common.remove"),
      icon: <DeleteIcon fontSize="small" />,
      danger: true,
      onClick: async () => {
        const ok = await confirm({
          title: t("common.confirmRemove", { name: `${consumerOf(c)} → ${targetOf(c)}` }),
          confirmLabel: t("common.remove"),
          danger: true,
        });
        if (ok) remove.mutate(c.id);
      },
    },
  ];

  const rows = conns.data?.filter((c) => !status || c.status === status);

  return (
    <>
      <PageHeader
        title={t("connections.title")}
        subtitle={t("connections.emptyHint")}
        actions={<PrimaryAction label={t("connections.create")} icon={<AddIcon />} onClick={() => setAdding(true)} />}
      />
      <FilterChips<StatusFilter>
        label={t("connections.columns.status")}
        value={status}
        onChange={setStatus}
        options={[
          { value: "", label: t("common.all") },
          { value: "active", label: t("connections.filterActive") },
          { value: "inactive", label: t("connections.filterInactive") },
        ]}
      />
      <ErrorText error={conns.error} />
      <DataList
        label={t("connections.title")}
        rows={rows}
        loading={conns.isLoading}
        rowKey={(c) => c.id}
        actions={actions}
        columns={[
          { key: "consumer", header: t("connections.columns.consumer"), render: consumerOf },
          { key: "target", header: t("connections.columns.target"), render: targetOf },
          { key: "status", header: t("connections.columns.status"), render: (c) => <StatusChip status={c.status} /> },
          { key: "created", header: t("common.created"), render: (c) => <RelativeTime iso={c.created_at} /> },
        ]}
        card={(c) => ({
          title: targetOf(c),
          subtitle: t("connections.from", { name: consumerOf(c) }),
          trailing: <StatusChip status={c.status} />,
          meta: <RelativeTime iso={c.created_at} />,
        })}
        empty={
          <EmptyState
            title={t("connections.empty")}
            action={
              <Button variant="outlined" startIcon={<AddIcon />} onClick={() => setAdding(true)}>
                {t("connections.create")}
              </Button>
            }
          />
        }
      />
      <ResponsiveSheet open={adding} onClose={() => setAdding(false)} title={t("connections.create")}>
        <ConnectionForm
          services={services.data ?? []}
          clients={clients.data ?? []}
          onDone={() => {
            setAdding(false);
            invalidate();
          }}
        />
      </ResponsiveSheet>
    </>
  );
}

function ConnectionForm({ services, clients, onDone }: { services: Service[]; clients: Client[]; onDone: () => void }) {
  const { t } = useTranslation();
  const [consumer, setConsumer] = useState("");
  const [target, setTarget] = useState("");
  const create = useMutation({
    mutationFn: () => {
      const [consumer_kind, consumer_id] = consumer.split(":");
      return api.post("/api/v1/connections", { consumer_kind, consumer_id, target_service_id: target });
    },
    onSuccess: onDone,
  });
  const agents = services.filter((s) => s.type === "a2a");
  return (
    <Stack
      component="form"
      spacing={2}
      sx={{ pt: 1 }}
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <TextField select required label={t("connections.consumerPlaceholder")} value={consumer} onChange={(e) => setConsumer(e.target.value)}>
        {agents.length > 0 && <ListSubheader>{t("types.a2aAgents")}</ListSubheader>}
        {agents.map((s) => (
          <MenuItem key={s.id} value={`service:${s.id}`}>
            {t("connections.agentLabel", { ref: ref(s) })}
          </MenuItem>
        ))}
        {clients.length > 0 && <ListSubheader>{t("nav.clients")}</ListSubheader>}
        {clients.map((c) => (
          <MenuItem key={c.id} value={`client:${c.id}`}>
            {t("connections.clientLabel", { ref: ref(c) })}
          </MenuItem>
        ))}
      </TextField>
      <TextField select required label={t("connections.targetPlaceholder")} value={target} onChange={(e) => setTarget(e.target.value)}>
        {services.map((s) => (
          <MenuItem key={s.id} value={s.id}>
            {t("connections.serviceLabel", { ref: ref(s), type: t(`types.${s.type}`) })}
          </MenuItem>
        ))}
      </TextField>
      <Button type="submit" variant="contained" size="large" disabled={!consumer || !target || create.isPending}>
        {t("connections.create")}
      </Button>
    </Stack>
  );
}
