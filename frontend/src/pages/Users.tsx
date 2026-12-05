import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Chip, MenuItem, Stack, TextField, Typography } from "@mui/material";
import AddIcon from "@mui/icons-material/PersonAddAlt";
import { api, type User } from "../api";
import { ErrorText } from "../components/common";
import { DataList, EmptyState, PageHeader, PrimaryAction, RelativeTime, ResponsiveSheet } from "../ui";

function RoleChip({ role }: { role: User["role"] }) {
  const { t } = useTranslation();
  return (
    <Chip
      size="small"
      label={role === "admin" ? t("users.roleAdmin") : t("users.roleUser")}
      color={role === "admin" ? "primary" : "default"}
      variant="outlined"
      sx={{ height: 22, fontSize: 12 }}
    />
  );
}

export function UsersPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const users = useQuery({ queryKey: ["users"], queryFn: () => api.get<User[]>("/api/v1/users") });
  const [adding, setAdding] = useState(false);
  return (
    <>
      <PageHeader
        title={t("users.title")}
        subtitle={t("users.hint")}
        actions={<PrimaryAction label={t("users.create")} icon={<AddIcon />} onClick={() => setAdding(true)} />}
      />
      <ErrorText error={users.error} />
      <DataList
        label={t("users.title")}
        rows={users.data}
        loading={users.isLoading}
        rowKey={(u) => u.id}
        columns={[
          { key: "email", header: t("users.columns.email"), render: (u) => u.email },
          { key: "namespace", header: t("users.columns.namespace"), render: (u) => <Typography variant="mono">{u.handle}</Typography> },
          { key: "role", header: t("users.columns.role"), render: (u) => <RoleChip role={u.role} /> },
          { key: "created", header: t("common.created"), render: (u) => <RelativeTime iso={u.created_at} /> },
        ]}
        card={(u) => ({
          title: u.handle,
          subtitle: u.email,
          trailing: <RoleChip role={u.role} />,
          meta: <RelativeTime iso={u.created_at} />,
        })}
        empty={<EmptyState title={t("users.empty")} />}
      />
      <ResponsiveSheet open={adding} onClose={() => setAdding(false)} title={t("users.create")}>
        <UserForm
          onDone={() => {
            setAdding(false);
            qc.invalidateQueries({ queryKey: ["users"] });
          }}
        />
      </ResponsiveSheet>
    </>
  );
}

function UserForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const [form, setForm] = useState({ email: "", handle: "", password: "", role: "user" });
  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });
  const create = useMutation({ mutationFn: () => api.post("/api/v1/users", form), onSuccess: onDone });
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
      <TextField label={t("users.form.email")} type="email" value={form.email} onChange={set("email")} required autoComplete="off" />
      <TextField
        label={t("users.form.handle")}
        helperText={t("users.hint")}
        value={form.handle}
        onChange={set("handle")}
        required
        autoCapitalize="none"
      />
      <TextField
        label={t("users.form.password")}
        type="password"
        value={form.password}
        onChange={set("password")}
        required
        autoComplete="new-password"
        slotProps={{ htmlInput: { minLength: 8 } }}
      />
      <TextField select label={t("users.columns.role")} value={form.role} onChange={set("role")}>
        <MenuItem value="user">{t("users.roleUser")}</MenuItem>
        <MenuItem value="admin">{t("users.roleAdmin")}</MenuItem>
      </TextField>
      <Button type="submit" variant="contained" size="large" disabled={create.isPending}>
        {t("users.create")}
      </Button>
    </Stack>
  );
}
