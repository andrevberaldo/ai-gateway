import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, FormControlLabel, MenuItem, Stack, Switch, TextField, Typography } from "@mui/material";
import AddIcon from "@mui/icons-material/Add";
import { api, type Service, type ServiceType } from "../api";
import { ErrorText, SecretBox } from "../components/common";
import {
  DataList,
  EmptyState,
  HealthChip,
  FilterChips,
  PageHeader,
  PrimaryAction,
  RelativeTime,
  ResponsiveSheet,
  StatusChip,
  TypeChip,
  VisibilityChip,
} from "../ui";

type TypeFilter = "" | ServiceType;

export function ServicesPage() {
  const { t } = useTranslation();
  const [type, setType] = useState<TypeFilter>("");
  const services = useQuery({
    queryKey: ["services", type],
    queryFn: () => api.get<Service[]>(`/api/v1/services${type ? `?type=${type}` : ""}`),
    refetchInterval: 15_000, // health changes on its own
  });
  const [adding, setAdding] = useState(false);
  const [apiKey, setApiKey] = useState("");
  const address = (s: Service) => `${s.namespace}/${s.alias}`;

  return (
    <>
      <PageHeader
        title={t("services.title")}
        actions={<PrimaryAction label={t("services.register")} icon={<AddIcon />} onClick={() => setAdding(true)} />}
      />
      {apiKey && <SecretBox label={t("services.agentApiKey")} value={apiKey} onClose={() => setApiKey("")} />}
      <FilterChips<TypeFilter>
        label={t("services.columns.type")}
        value={type}
        onChange={setType}
        options={[
          { value: "", label: t("common.all") },
          { value: "a2a", label: t("types.a2aAgents") },
          { value: "mcp", label: t("types.mcp") },
          { value: "rest", label: t("types.rest") },
        ]}
      />
      <ErrorText error={services.error} />
      <DataList
        label={t("services.title")}
        rows={services.data}
        loading={services.isLoading}
        rowKey={(s) => s.id}
        href={(s) => `/services/${s.id}`}
        columns={[
          {
            key: "name",
            header: t("services.columns.name"),
            render: (s) => (
              <>
                <Typography variant="body2" sx={{ fontWeight: 600 }}>
                  {s.name || s.alias}
                </Typography>
                <Typography variant="mono" component="div" color="text.secondary">
                  {address(s)}
                </Typography>
              </>
            ),
          },
          { key: "type", header: t("services.columns.type"), render: (s) => <TypeChip type={s.type} /> },
          { key: "status", header: t("services.columns.status"), render: (s) => <StatusChip status={s.status} /> },
          { key: "health", header: t("services.columns.health"), render: (s) => <HealthChip health={s} /> },
          {
            key: "visibility",
            header: t("services.columns.visibility"),
            render: (s) => <VisibilityChip isPublic={s.public} />,
          },
          {
            key: "lastSeen",
            header: t("services.columns.lastSeen"),
            render: (s) => (s.last_seen_at ? <RelativeTime iso={s.last_seen_at} /> : t("common.empty")),
          },
        ]}
        card={(s) => ({
          title: s.name || s.alias,
          subtitle: <Typography variant="mono">{address(s)}</Typography>,
          trailing: <StatusChip status={s.status} />,
          meta: (
            <>
              <TypeChip type={s.type} />
              <HealthChip health={s} />
              <VisibilityChip isPublic={s.public} />
              {s.last_seen_at && <RelativeTime iso={s.last_seen_at} />}
            </>
          ),
        })}
        empty={
          <EmptyState
            title={t("services.empty")}
            description={t("services.emptyHint")}
            action={
              <Button variant="outlined" startIcon={<AddIcon />} onClick={() => setAdding(true)}>
                {t("services.register")}
              </Button>
            }
          />
        }
      />
      <ResponsiveSheet open={adding} onClose={() => setAdding(false)} title={t("services.register")}>
        <RegisterForm
          onDone={(key) => {
            setAdding(false);
            if (key) setApiKey(key);
          }}
        />
      </ResponsiveSheet>
    </>
  );
}

/** Manual registration, for third-party MCP servers and APIs that cannot register themselves. */
function RegisterForm({ onDone }: { onDone: (apiKey?: string) => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [form, setForm] = useState({
    type: "mcp" as ServiceType,
    alias: "",
    url: "",
    descriptor_url: "",
    health_url: "/healthz",
    authKind: "",
    header_name: "",
    value: "",
    mcp_export: false,
    public: false, // new services start private
  });
  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  const create = useMutation({
    mutationFn: () =>
      api.post<{ api_key?: string }>("/api/v1/services", {
        type: form.type,
        alias: form.alias,
        url: form.url,
        descriptor_url: form.type === "rest" ? form.descriptor_url : undefined,
        health_url: form.health_url.trim() || undefined,
        mcp_export: form.type === "a2a" ? form.mcp_export : undefined,
        public: form.public,
        outbound_auth: form.authKind
          ? { kind: form.authKind, header_name: form.header_name || undefined, value: form.value }
          : undefined,
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["services"] });
      onDone(res.api_key);
    },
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
      <TextField select label={t("services.form.type")} value={form.type} onChange={set("type")}>
        <MenuItem value="a2a">{t("types.a2aAgent")}</MenuItem>
        <MenuItem value="mcp">{t("types.mcp")}</MenuItem>
        <MenuItem value="rest">{t("types.rest")}</MenuItem>
      </TextField>
      <TextField
        label={t("services.form.alias")}
        value={form.alias}
        onChange={set("alias")}
        placeholder={t("services.form.aliasPlaceholder")}
        required
        autoCapitalize="none"
      />
      <TextField
        label={form.type === "mcp" ? t("services.form.urlMcp") : t("services.form.urlBase")}
        value={form.url}
        onChange={set("url")}
        placeholder="https://..."
        type="url"
        required
      />
      {form.type === "rest" && (
        <TextField
          label={t("services.form.openapiUrl")}
          value={form.descriptor_url}
          onChange={set("descriptor_url")}
          type="url"
          required
        />
      )}
      {form.type === "a2a" && (
        <Stack spacing={0.25}>
          <FormControlLabel
            control={<Switch checked={form.mcp_export} onChange={(e) => setForm({ ...form, mcp_export: e.target.checked })} />}
            label={t("services.form.mcpExport")}
          />
          <Typography variant="body2" color="text.secondary">
            {t("services.form.mcpExportHint")}
          </Typography>
        </Stack>
      )}
      <Stack spacing={0.25}>
        <FormControlLabel
          control={<Switch checked={form.public} onChange={(e) => setForm({ ...form, public: e.target.checked })} />}
          label={t("services.form.public")}
        />
        <Typography variant="body2" color="text.secondary">
          {t("services.form.publicHint")}
        </Typography>
      </Stack>
      <TextField
        label={t("services.form.healthUrl")}
        value={form.health_url}
        onChange={set("health_url")}
        placeholder="/healthz"
        helperText={t("services.form.healthUrlHint")}
        autoCapitalize="none"
      />
      <TextField
        select
        label={t("services.form.outboundCredential")}
        value={form.authKind}
        onChange={set("authKind")}
        slotProps={{ inputLabel: { shrink: true }, select: { displayEmpty: true } }}
      >
        <MenuItem value="">{t("services.form.authNone")}</MenuItem>
        <MenuItem value="bearer">{t("services.form.authBearer")}</MenuItem>
        <MenuItem value="header">{t("services.form.authHeader")}</MenuItem>
      </TextField>
      {form.authKind === "header" && (
        <TextField label={t("services.form.headerName")} value={form.header_name} onChange={set("header_name")} required />
      )}
      {form.authKind && (
        <TextField label={t("services.form.value")} type="password" value={form.value} onChange={set("value")} required />
      )}
      <Button type="submit" variant="contained" size="large" disabled={create.isPending}>
        {create.isPending ? t("services.form.validating") : t("services.form.submit")}
      </Button>
    </Stack>
  );
}
