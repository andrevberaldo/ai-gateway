import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@mui/material";
import { api, type RegistrationToken, type ServiceType } from "../api";
import { ErrorText, SecretBox, Section } from "../components/common";
import { formatDateTime } from "../i18n/format";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

export function TokensPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const tokens = useQuery({
    queryKey: ["tokens"],
    queryFn: () => api.get<RegistrationToken[]>("/api/v1/registration-tokens"),
  });
  const [form, setForm] = useState({
    description: "",
    allowed_types: [...TYPES],
    auto_approve: false,
    single_use: true,
    expires_in_hours: 24,
  });
  const [secret, setSecret] = useState("");

  const create = useMutation({
    mutationFn: () => api.post<{ token: string }>("/api/v1/registration-tokens", form),
    onSuccess: (r) => {
      setSecret(r.token);
      qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) => api.del(`/api/v1/registration-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });

  return (
    <Section title={t("tokens.title")}>
      {secret && <SecretBox label={t("tokens.token")} value={secret} onClose={() => setSecret("")} />}
      <div className="row">
        <input
          placeholder={t("tokens.descriptionPlaceholder")}
          value={form.description}
          onChange={(e) => setForm({ ...form, description: e.target.value })}
        />
        {TYPES.map((type) => (
          <label key={type}>
            <input
              type="checkbox"
              checked={form.allowed_types.includes(type)}
              onChange={() =>
                setForm({
                  ...form,
                  allowed_types: form.allowed_types.includes(type)
                    ? form.allowed_types.filter((x) => x !== type)
                    : [...form.allowed_types, type],
                })
              }
            />{" "}
            {t(`types.${type}`)}
          </label>
        ))}
        <label>
          <input type="checkbox" checked={form.auto_approve} onChange={(e) => setForm({ ...form, auto_approve: e.target.checked })} />{" "}
          {t("tokens.autoApprove")}
        </label>
        <label>
          <input type="checkbox" checked={form.single_use} onChange={(e) => setForm({ ...form, single_use: e.target.checked })} />{" "}
          {t("tokens.singleUse")}
        </label>
        <label>
          {t("tokens.validityHours")}{" "}
          <input
            type="number"
            min={0}
            value={form.expires_in_hours}
            onChange={(e) => setForm({ ...form, expires_in_hours: Number(e.target.value) })}
          />
        </label>
        <Button size="small" variant="contained" disabled={!form.allowed_types.length} onClick={() => create.mutate()}>
          {t("tokens.create")}
        </Button>
      </div>
      <ErrorText error={tokens.error} />
      <table>
        <thead>
          <tr>
            <th>{t("tokens.columns.description")}</th>
            <th>{t("tokens.columns.types")}</th>
            <th>{t("tokens.columns.approval")}</th>
            <th>{t("tokens.columns.usage")}</th>
            <th>{t("tokens.columns.expires")}</th>
            <th>{t("tokens.columns.state")}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {tokens.data?.map((tok) => (
            <tr key={tok.id}>
              <td>{tok.description}</td>
              <td>{tok.allowed_types.map((type) => t(`types.${type}`)).join(", ")}</td>
              <td>{tok.auto_approve ? t("tokens.automatic") : t("tokens.manual")}</td>
              <td>{tok.single_use ? t("tokens.single") : t("tokens.multiple")}</td>
              <td>{tok.expires_at ? formatDateTime(tok.expires_at) : t("tokens.never")}</td>
              <td>
                {tok.revoked_at ? t("tokens.revoked") : tok.used_at && tok.single_use ? t("tokens.used") : t("tokens.valid")}
              </td>
              <td>{!tok.revoked_at && <Button size="small" variant="outlined" onClick={() => revoke.mutate(tok.id)}>{t("tokens.revoke")}</Button>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
