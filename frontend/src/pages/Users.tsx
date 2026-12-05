import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@mui/material";
import { api, type User } from "../api";
import { ErrorText, Section } from "../components/common";

export function UsersPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const users = useQuery({ queryKey: ["users"], queryFn: () => api.get<User[]>("/api/v1/users") });
  const [form, setForm] = useState({ email: "", handle: "", password: "", role: "user" });
  const create = useMutation({
    mutationFn: () => api.post("/api/v1/users", form),
    onSuccess: () => {
      setForm({ email: "", handle: "", password: "", role: "user" });
      qc.invalidateQueries({ queryKey: ["users"] });
    },
  });
  return (
    <Section title={t("users.title")}>
      <p className="muted">{t("users.hint")}</p>
      <div className="row">
        <input placeholder={t("users.emailPlaceholder")} value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
        <input placeholder={t("users.handlePlaceholder")} value={form.handle} onChange={(e) => setForm({ ...form, handle: e.target.value })} />
        <input
          type="password"
          placeholder={t("users.passwordPlaceholder")}
          value={form.password}
          onChange={(e) => setForm({ ...form, password: e.target.value })}
        />
        <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
          <option value="user">{t("users.roleUser")}</option>
          <option value="admin">{t("users.roleAdmin")}</option>
        </select>
        <Button size="small" variant="contained" onClick={() => create.mutate()}>{t("users.create")}</Button>
      </div>
      <ErrorText error={users.error} />
      <table>
        <thead>
          <tr>
            <th>{t("users.columns.email")}</th>
            <th>{t("users.columns.namespace")}</th>
            <th>{t("users.columns.role")}</th>
          </tr>
        </thead>
        <tbody>
          {users.data?.map((u) => (
            <tr key={u.id}>
              <td>{u.email}</td>
              <td>{u.handle}</td>
              <td>{u.role === "admin" ? t("users.roleAdmin") : t("users.roleUser")}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
