import { useState } from "react";
import { useNavigate, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type ServiceDetail } from "../api";
import { useUser } from "../App";
import { AgentGraph } from "../components/AgentGraph";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";
import { formatDateTime } from "../i18n/format";

export function ServiceDetailPage() {
  const { t } = useTranslation();
  const { id } = useParams();
  const user = useUser();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [secret, setSecret] = useState("");
  const detail = useQuery({
    queryKey: ["service", id],
    queryFn: () => api.get<ServiceDetail>(`/api/v1/services/${id}`),
  });
  const refresh = () => qc.invalidateQueries({ queryKey: ["service", id] });

  const patch = useMutation({
    mutationFn: (body: object) => api.patch(`/api/v1/services/${id}`, body),
    onSuccess: () => {
      refresh();
      qc.invalidateQueries({ queryKey: ["graph"] });
    },
  });
  const refetch = useMutation({ mutationFn: () => api.post(`/api/v1/services/${id}/refresh`), onSuccess: refresh });
  const rotate = useMutation({
    mutationFn: () => api.post<{ api_key: string }>(`/api/v1/services/${id}/credentials`, { kind: "inbound_api_key" }),
    onSuccess: (r) => setSecret(r.api_key),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/v1/services/${id}`),
    onSuccess: () => navigate("/services"),
  });

  if (detail.isLoading) return <p>{t("common.loading")}</p>;
  if (detail.error) return <ErrorText error={detail.error} />;
  const { service: s, descriptor, gateway_url, history, has_outbound_auth } = detail.data!;
  const sum = descriptor?.summary ?? {};
  const canManage = user.role === "admin" || user.id === s.owner_user_id;

  return (
    <>
      <Section
        title={`${s.name} (${s.namespace}/${s.alias})`}
        actions={
          canManage && (
            <div className="row">
              {user.role === "admin" && s.status === "pending" && (
                <button onClick={() => patch.mutate({ status: "active" })}>{t("serviceDetail.approve")}</button>
              )}
              {s.status !== "disabled" ? (
                <button onClick={() => patch.mutate({ status: "disabled" })}>{t("common.disable")}</button>
              ) : (
                user.role === "admin" && <button onClick={() => patch.mutate({ status: "active" })}>{t("serviceDetail.reactivate")}</button>
              )}
              <button
                onClick={() => {
                  const alias = prompt(t("serviceDetail.newAliasPrompt"), s.alias);
                  if (alias && alias !== s.alias) patch.mutate({ alias });
                }}
              >
                {t("serviceDetail.renameAlias")}
              </button>
              <button onClick={() => refetch.mutate()}>{t("serviceDetail.refreshDescriptor")}</button>
              {s.type === "a2a" && <button onClick={() => rotate.mutate()}>{t("serviceDetail.newApiKey")}</button>}
              <button
                className="danger"
                onClick={() => confirm(t("common.confirmRemove", { name: `${s.namespace}/${s.alias}` })) && remove.mutate()}
              >
                {t("common.remove")}
              </button>
            </div>
          )
        }
      >
        {secret && <SecretBox label={t("serviceDetail.newAgentApiKey")} value={secret} onClose={() => setSecret("")} />}
        <ErrorText error={patch.error ?? refetch.error ?? rotate.error ?? remove.error} />
        <dl className="props">
          <dt>{t("serviceDetail.props.status")}</dt>
          <dd>
            <StatusBadge status={s.status} /> {s.last_error && <span className="error">{s.last_error}</span>}
          </dd>
          <dt>{t("serviceDetail.props.type")}</dt>
          <dd>{t(`types.${s.type}`)}</dd>
          <dt>{t("serviceDetail.props.gatewayAddress")}</dt>
          <dd>
            <code>{gateway_url}</code>
          </dd>
          <dt>{t("serviceDetail.props.realUrl")}</dt>
          <dd>
            <code>{s.base_url}</code>
          </dd>
          <dt>{t("serviceDetail.props.outboundCredential")}</dt>
          <dd>{has_outbound_auth ? t("serviceDetail.configured") : t("common.none")}</dd>
          <dt>{t("serviceDetail.props.description")}</dt>
          <dd>{s.description || t("common.empty")}</dd>
        </dl>
      </Section>

      {s.type === "a2a" && (
        <Section title={t("serviceDetail.agentView")}>
          <AgentGraph serviceId={s.id} />
        </Section>
      )}
      {s.type !== "a2a" && (
        <Section title={t("serviceDetail.consumers")}>
          <AgentGraph serviceId={s.id} />
        </Section>
      )}

      <Section title={t("serviceDetail.descriptorTitle", {
          kind: descriptor?.kind ?? t("common.none"),
          version: descriptor?.protocol_version ?? t("common.empty"),
        })}>
        {sum.skills && (
          <ul>
            {sum.skills.map((k) => (
              <li key={k.id}>
                <strong>{k.name}</strong>: {k.description}
              </li>
            ))}
          </ul>
        )}
        {sum.tools && (
          <ul>
            {sum.tools.map((t) => (
              <li key={t.name}>
                <code>{t.name}</code>: {t.description}
              </li>
            ))}
          </ul>
        )}
        {sum.operations && (
          <ul>
            {sum.operations.map((o) => (
              <li key={o.method + o.path}>
                <code>
                  {o.method} {o.path}
                </code>{" "}
                {o.summary}
              </li>
            ))}
          </ul>
        )}
        <details>
          <summary>{t("serviceDetail.fullDescriptor", { count: history.length })}</summary>
          <pre>{JSON.stringify(descriptor?.body, null, 2)}</pre>
          <ul>
            {history.map((h) => (
              <li key={h.id}>
                {formatDateTime(h.fetched_at)} · {h.hash.slice(0, 12)}
              </li>
            ))}
          </ul>
        </details>
      </Section>
    </>
  );
}
