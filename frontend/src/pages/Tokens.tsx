import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Button,
  Checkbox,
  Chip,
  FormControlLabel,
  FormGroup,
  FormLabel,
  Stack,
  Switch,
  TextField,
} from "@mui/material";
import AddIcon from "@mui/icons-material/Add";
import BlockIcon from "@mui/icons-material/Block";
import { api, type RegistrationToken, type ServiceType } from "../api";
import { ErrorText, SecretBox } from "../components/common";
import { DataList, EmptyState, PageHeader, PrimaryAction, RelativeTime, ResponsiveSheet, TypeChip, useDialogs } from "../ui";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

type TokenState = "valid" | "used" | "revoked";
const stateOf = (tok: RegistrationToken): TokenState =>
  tok.revoked_at ? "revoked" : tok.used_at && tok.single_use ? "used" : "valid";

function StateChip({ state }: { state: TokenState }) {
  const { t } = useTranslation();
  return (
    <Chip
      size="small"
      label={t(`tokens.${state}`)}
      color={state === "valid" ? "success" : "default"}
      variant={state === "valid" ? "filled" : "outlined"}
      sx={{ height: 22, fontSize: 12 }}
    />
  );
}

export function TokensPage() {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const tokens = useQuery({
    queryKey: ["tokens"],
    queryFn: () => api.get<RegistrationToken[]>("/api/v1/registration-tokens"),
  });
  const [adding, setAdding] = useState(false);
  const [secret, setSecret] = useState("");

  const revoke = useMutation({
    mutationFn: (id: string) => api.del(`/api/v1/registration-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });

  const rules = (tok: RegistrationToken) =>
    `${tok.auto_approve ? t("tokens.automatic") : t("tokens.manual")} · ${tok.single_use ? t("tokens.single") : t("tokens.multiple")}`;
  const expires = (tok: RegistrationToken) => (tok.expires_at ? <RelativeTime iso={tok.expires_at} /> : t("tokens.never"));
  const types = (tok: RegistrationToken) => (
    <Stack direction="row" spacing={0.5}>
      {tok.allowed_types.map((type) => (
        <TypeChip key={type} type={type} />
      ))}
    </Stack>
  );

  return (
    <>
      <PageHeader
        title={t("tokens.title")}
        subtitle={t("tokens.emptyHint")}
        actions={<PrimaryAction label={t("tokens.create")} icon={<AddIcon />} onClick={() => setAdding(true)} />}
      />
      {secret && <SecretBox label={t("tokens.token")} value={secret} onClose={() => setSecret("")} />}
      <ErrorText error={tokens.error} />
      <DataList
        label={t("tokens.title")}
        rows={tokens.data}
        loading={tokens.isLoading}
        rowKey={(tok) => tok.id}
        actions={(tok) => [
          {
            label: t("tokens.revoke"),
            icon: <BlockIcon fontSize="small" />,
            danger: true,
            hidden: !!tok.revoked_at,
            onClick: async () => {
              if (await confirm({ title: t("tokens.confirmRevoke"), confirmLabel: t("tokens.revoke"), danger: true }))
                revoke.mutate(tok.id);
            },
          },
        ]}
        columns={[
          { key: "description", header: t("tokens.columns.description"), render: (tok) => tok.description || t("common.empty") },
          { key: "types", header: t("tokens.columns.types"), render: types },
          { key: "approval", header: t("tokens.columns.approval"), render: (tok) => (tok.auto_approve ? t("tokens.automatic") : t("tokens.manual")) },
          { key: "usage", header: t("tokens.columns.usage"), render: (tok) => (tok.single_use ? t("tokens.single") : t("tokens.multiple")) },
          { key: "expires", header: t("tokens.columns.expires"), render: expires },
          { key: "state", header: t("tokens.columns.state"), render: (tok) => <StateChip state={stateOf(tok)} /> },
        ]}
        card={(tok) => ({
          title: tok.description || t("tokens.untitled"),
          trailing: <StateChip state={stateOf(tok)} />,
          subtitle: rules(tok),
          meta: (
            <>
              {types(tok)}
              <span>
                {t("tokens.columns.expires")}: {expires(tok)}
              </span>
            </>
          ),
        })}
        empty={
          <EmptyState
            title={t("tokens.empty")}
            action={
              <Button variant="outlined" startIcon={<AddIcon />} onClick={() => setAdding(true)}>
                {t("tokens.create")}
              </Button>
            }
          />
        }
      />
      <ResponsiveSheet open={adding} onClose={() => setAdding(false)} title={t("tokens.create")}>
        <TokenForm
          onDone={(token) => {
            setAdding(false);
            setSecret(token);
            qc.invalidateQueries({ queryKey: ["tokens"] });
          }}
        />
      </ResponsiveSheet>
    </>
  );
}

function TokenForm({ onDone }: { onDone: (token: string) => void }) {
  const { t } = useTranslation();
  const [form, setForm] = useState({
    description: "",
    allowed_types: [...TYPES],
    auto_approve: false,
    single_use: true,
    expires_in_hours: 24,
  });
  const create = useMutation({
    mutationFn: () => api.post<{ token: string }>("/api/v1/registration-tokens", form),
    onSuccess: (r) => onDone(r.token),
  });
  const toggleType = (type: ServiceType) =>
    setForm({
      ...form,
      allowed_types: form.allowed_types.includes(type)
        ? form.allowed_types.filter((x) => x !== type)
        : [...form.allowed_types, type],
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
        label={t("tokens.form.description")}
        value={form.description}
        onChange={(e) => setForm({ ...form, description: e.target.value })}
      />
      <div>
        <FormLabel component="legend">{t("tokens.columns.types")}</FormLabel>
        <FormGroup row>
          {TYPES.map((type) => (
            <FormControlLabel
              key={type}
              control={<Checkbox checked={form.allowed_types.includes(type)} onChange={() => toggleType(type)} />}
              label={t(`types.${type}`)}
            />
          ))}
        </FormGroup>
      </div>
      <FormControlLabel
        control={<Switch checked={form.auto_approve} onChange={(e) => setForm({ ...form, auto_approve: e.target.checked })} />}
        label={t("tokens.form.autoApprove")}
      />
      <FormControlLabel
        control={<Switch checked={form.single_use} onChange={(e) => setForm({ ...form, single_use: e.target.checked })} />}
        label={t("tokens.form.singleUse")}
      />
      <TextField
        type="number"
        label={t("tokens.form.validity")}
        value={form.expires_in_hours}
        onChange={(e) => setForm({ ...form, expires_in_hours: Number(e.target.value) })}
        slotProps={{ htmlInput: { min: 0, inputMode: "numeric" } }}
      />
      <Button type="submit" variant="contained" size="large" disabled={!form.allowed_types.length || create.isPending}>
        {t("tokens.create")}
      </Button>
    </Stack>
  );
}
