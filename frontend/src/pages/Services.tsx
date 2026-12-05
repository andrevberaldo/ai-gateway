import { useState, type FormEvent } from "react";
import { Link } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@mui/material";
import { api, type Service, type ServiceType } from "../api";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";
import { formatDateTime } from "../i18n/format";

export function ServicesPage() {
  const { t } = useTranslation();
  const [type, setType] = useState("");
  const services = useQuery({
    queryKey: ["services", type],
    queryFn: () => api.get<Service[]>(`/api/v1/services${type ? `?type=${type}` : ""}`),
  });
  const [adding, setAdding] = useState(false);

  return (
    <>
      <Section
        title={t("services.title")}
        actions={
          <div className="row">
            <select value={type} onChange={(e) => setType(e.target.value)}>
              <option value="">{t("types.allTypes")}</option>
              <option value="a2a">{t("types.a2aAgents")}</option>
              <option value="mcp">{t("types.mcp")}</option>
              <option value="rest">{t("types.rest")}</option>
            </select>
            <Button size="small" variant="contained" onClick={() => setAdding(!adding)}>{adding ? t("common.cancel") : t("services.register")}</Button>
          </div>
        }
      >
        {adding && <RegisterForm onDone={() => setAdding(false)} />}
        <ErrorText error={services.error} />
        <table>
          <thead>
            <tr>
              <th>{t("services.columns.address")}</th>
              <th>{t("services.columns.name")}</th>
              <th>{t("services.columns.type")}</th>
              <th>{t("services.columns.status")}</th>
              <th>{t("services.columns.lastSeen")}</th>
            </tr>
          </thead>
          <tbody>
            {services.data?.map((s) => (
              <tr key={s.id}>
                <td>
                  <Link to={`/services/${s.id}`}>
                    {s.namespace}/{s.alias}
                  </Link>
                </td>
                <td>{s.name}</td>
                <td>{t(`types.${s.type}`)}</td>
                <td>
                  <StatusBadge status={s.status} />
                </td>
                <td>{s.last_seen_at ? formatDateTime(s.last_seen_at) : t("common.empty")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

/** Manual registration, for third-party MCP servers and APIs that cannot register themselves. */
function RegisterForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [form, setForm] = useState({
    type: "mcp" as ServiceType,
    alias: "",
    url: "",
    descriptor_url: "",
    authKind: "",
    header_name: "",
    value: "",
  });
  const [apiKey, setApiKey] = useState("");
  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  const create = useMutation({
    mutationFn: () =>
      api.post<{ api_key?: string }>("/api/v1/services", {
        type: form.type,
        alias: form.alias,
        url: form.url,
        descriptor_url: form.type === "rest" ? form.descriptor_url : undefined,
        outbound_auth: form.authKind
          ? { kind: form.authKind, header_name: form.header_name || undefined, value: form.value }
          : undefined,
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["services"] });
      if (res.api_key) setApiKey(res.api_key);
      else onDone();
    },
  });

  if (apiKey) return <SecretBox label={t("services.agentApiKey")} value={apiKey} onClose={onDone} />;

  return (
    <form
      className="form-grid"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label>
        {t("services.form.type")}
        <select value={form.type} onChange={set("type")}>
          <option value="a2a">{t("types.a2aAgent")}</option>
          <option value="mcp">{t("types.mcp")}</option>
          <option value="rest">{t("types.rest")}</option>
        </select>
      </label>
      <label>
        {t("services.form.alias")}
        <input value={form.alias} onChange={set("alias")} placeholder={t("services.form.aliasPlaceholder")} required />
      </label>
      <label>
        {form.type === "mcp" ? t("services.form.urlMcp") : t("services.form.urlBase")}
        <input value={form.url} onChange={set("url")} placeholder="https://..." required />
      </label>
      {form.type === "rest" && (
        <label>
          {t("services.form.openapiUrl")}
          <input value={form.descriptor_url} onChange={set("descriptor_url")} required />
        </label>
      )}
      <label>
        {t("services.form.outboundCredential")}
        <select value={form.authKind} onChange={set("authKind")}>
          <option value="">{t("services.form.authNone")}</option>
          <option value="bearer">{t("services.form.authBearer")}</option>
          <option value="header">{t("services.form.authHeader")}</option>
        </select>
      </label>
      {form.authKind === "header" && (
        <label>
          {t("services.form.headerName")}
          <input value={form.header_name} onChange={set("header_name")} required />
        </label>
      )}
      {form.authKind && (
        <label>
          {t("services.form.value")}
          <input type="password" value={form.value} onChange={set("value")} required />
        </label>
      )}
      <div>
        <Button type="submit" variant="contained" disabled={create.isPending}>
          {create.isPending ? t("services.form.validating") : t("services.form.submit")}
        </Button>
      </div>
    </form>
  );
}
