import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useDialogs } from "../ui";
import { Button } from "@mui/material";
import { api, ref, type Client } from "../api";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";

/** External clients: apps or users that consume services with their own API key. */
export function ClientsPage() {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const clients = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Client[]>("/api/v1/clients") });
  const [form, setForm] = useState({ alias: "", name: "", kind: "app" });
  const [secret, setSecret] = useState("");
  const invalidate = () => qc.invalidateQueries({ queryKey: ["clients"] });

  const create = useMutation({
    mutationFn: () => api.post<{ api_key: string }>("/api/v1/clients", form),
    onSuccess: (r) => {
      setSecret(r.api_key);
      setForm({ alias: "", name: "", kind: "app" });
      invalidate();
    },
  });
  const rotate = useMutation({
    mutationFn: (id: string) => api.post<{ api_key: string }>(`/api/v1/clients/${id}/credentials`),
    onSuccess: (r) => setSecret(r.api_key),
  });
  const toggle = useMutation({
    mutationFn: (c: Client) => api.patch(`/api/v1/clients/${c.id}`, { status: c.status === "active" ? "disabled" : "active" }),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/v1/clients/${id}`), onSuccess: invalidate });

  return (
    <Section title={t("clients.title")}>
      {secret && <SecretBox label={t("clients.apiKey")} value={secret} onClose={() => setSecret("")} />}
      <div className="row">
        <input placeholder={t("clients.aliasPlaceholder")} value={form.alias} onChange={(e) => setForm({ ...form, alias: e.target.value })} />
        <input placeholder={t("clients.namePlaceholder")} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        <select value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}>
          <option value="app">{t("clients.kindApp")}</option>
          <option value="user">{t("clients.kindUser")}</option>
        </select>
        <Button size="small" variant="outlined" disabled={!form.alias} onClick={() => create.mutate()}>
          {t("clients.create")}
        </Button>
      </div>
      <ErrorText error={clients.error} />
      <table>
        <thead>
          <tr>
            <th>{t("clients.columns.address")}</th>
            <th>{t("clients.columns.name")}</th>
            <th>{t("clients.columns.type")}</th>
            <th>{t("clients.columns.status")}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {clients.data?.map((c) => (
            <tr key={c.id}>
              <td>{ref(c)}</td>
              <td>{c.name}</td>
              <td>{t(`types.${c.kind}`)}</td>
              <td>
                <StatusBadge status={c.status} />
              </td>
              <td className="row">
                <Button size="small" variant="outlined" onClick={() => rotate.mutate(c.id)}>{t("clients.newApiKey")}</Button>
                <Button size="small" variant="outlined" onClick={() => toggle.mutate(c)}>{c.status === "active" ? t("common.disable") : t("common.enable")}</Button>
                <Button size="small" color="error" onClick={async () =>
                    (await confirm({ title: t("common.confirmRemove", { name: ref(c) }), confirmLabel: t("common.remove"), danger: true })) &&
                    remove.mutate(c.id)
                  }>
                  {t("common.remove")}
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
