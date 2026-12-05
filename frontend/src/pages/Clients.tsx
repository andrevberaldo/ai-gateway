import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, MenuItem, Stack, TextField, Typography } from "@mui/material";
import AddIcon from "@mui/icons-material/Add";
import KeyIcon from "@mui/icons-material/KeyOutlined";
import BlockIcon from "@mui/icons-material/Block";
import CheckIcon from "@mui/icons-material/CheckCircleOutlineOutlined";
import DeleteIcon from "@mui/icons-material/DeleteOutlined";
import { api, ref, type Client } from "../api";
import { ErrorText, SecretBox } from "../components/common";
import {
  DataList,
  EmptyState,
  PageHeader,
  PrimaryAction,
  RelativeTime,
  ResponsiveSheet,
  StatusChip,
  TypeChip,
  useDialogs,
} from "../ui";

/** External clients: apps or users that consume services with their own API key. */
export function ClientsPage() {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const clients = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Client[]>("/api/v1/clients") });
  const [adding, setAdding] = useState(false);
  const [secret, setSecret] = useState("");
  const invalidate = () => qc.invalidateQueries({ queryKey: ["clients"] });

  const rotate = useMutation({
    mutationFn: (id: string) => api.post<{ api_key: string }>(`/api/v1/clients/${id}/credentials`),
    onSuccess: (r) => setSecret(r.api_key),
  });
  const toggle = useMutation({
    mutationFn: (c: Client) => api.patch(`/api/v1/clients/${c.id}`, { status: c.status === "active" ? "disabled" : "active" }),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/v1/clients/${id}`), onSuccess: invalidate });

  const actions = (c: Client) => [
    { label: t("clients.newApiKey"), icon: <KeyIcon fontSize="small" />, onClick: () => rotate.mutate(c.id) },
    c.status === "active"
      ? { label: t("common.disable"), icon: <BlockIcon fontSize="small" />, onClick: () => toggle.mutate(c) }
      : { label: t("common.enable"), icon: <CheckIcon fontSize="small" />, onClick: () => toggle.mutate(c) },
    {
      label: t("common.remove"),
      icon: <DeleteIcon fontSize="small" />,
      danger: true,
      onClick: async () => {
        if (await confirm({ title: t("common.confirmRemove", { name: ref(c) }), confirmLabel: t("common.remove"), danger: true }))
          remove.mutate(c.id);
      },
    },
  ];

  return (
    <>
      <PageHeader
        title={t("clients.title")}
        subtitle={t("clients.emptyHint")}
        actions={<PrimaryAction label={t("clients.create")} icon={<AddIcon />} onClick={() => setAdding(true)} />}
      />
      {secret && <SecretBox label={t("clients.apiKey")} value={secret} onClose={() => setSecret("")} />}
      <ErrorText error={clients.error} />
      <DataList
        label={t("clients.title")}
        rows={clients.data}
        loading={clients.isLoading}
        rowKey={(c) => c.id}
        actions={actions}
        columns={[
          {
            key: "name",
            header: t("clients.columns.name"),
            render: (c) => (
              <>
                <Typography variant="body2" sx={{ fontWeight: 600 }}>
                  {c.name || c.alias}
                </Typography>
                <Typography variant="mono" component="div" color="text.secondary">
                  {ref(c)}
                </Typography>
              </>
            ),
          },
          { key: "type", header: t("clients.columns.type"), render: (c) => <TypeChip type={c.kind} /> },
          { key: "status", header: t("clients.columns.status"), render: (c) => <StatusChip status={c.status} /> },
          { key: "created", header: t("common.created"), render: (c) => <RelativeTime iso={c.created_at} /> },
        ]}
        card={(c) => ({
          title: c.name || c.alias,
          subtitle: <Typography variant="mono">{ref(c)}</Typography>,
          trailing: <StatusChip status={c.status} />,
          meta: (
            <>
              <TypeChip type={c.kind} />
              <RelativeTime iso={c.created_at} />
            </>
          ),
        })}
        empty={
          <EmptyState
            title={t("clients.empty")}
            action={
              <Button variant="outlined" startIcon={<AddIcon />} onClick={() => setAdding(true)}>
                {t("clients.create")}
              </Button>
            }
          />
        }
      />
      <ResponsiveSheet open={adding} onClose={() => setAdding(false)} title={t("clients.create")}>
        <ClientForm
          onDone={(key) => {
            setAdding(false);
            setSecret(key);
            invalidate();
          }}
        />
      </ResponsiveSheet>
    </>
  );
}

function ClientForm({ onDone }: { onDone: (apiKey: string) => void }) {
  const { t } = useTranslation();
  const [form, setForm] = useState({ alias: "", name: "", kind: "app" });
  const create = useMutation({
    mutationFn: () => api.post<{ api_key: string }>("/api/v1/clients", form),
    onSuccess: (r) => onDone(r.api_key),
  });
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
      <TextField
        label={t("clients.form.alias")}
        value={form.alias}
        onChange={(e) => setForm({ ...form, alias: e.target.value })}
        required
        autoCapitalize="none"
      />
      <TextField label={t("clients.form.name")} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
      <TextField select label={t("clients.form.kind")} value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}>
        <MenuItem value="app">{t("clients.kindApp")}</MenuItem>
        <MenuItem value="user">{t("clients.kindUser")}</MenuItem>
      </TextField>
      <Button type="submit" variant="contained" size="large" disabled={create.isPending}>
        {t("clients.create")}
      </Button>
    </Stack>
  );
}
