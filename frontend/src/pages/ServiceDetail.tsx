import { useState } from "react";
import { useNavigate, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ServiceDetail } from "../api";
import { useUser } from "../App";
import { AgentGraph } from "../components/AgentGraph";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";

export function ServiceDetailPage() {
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

  if (detail.isLoading) return <p>Carregando...</p>;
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
                <button onClick={() => patch.mutate({ status: "active" })}>Aprovar</button>
              )}
              {s.status !== "disabled" ? (
                <button onClick={() => patch.mutate({ status: "disabled" })}>Desativar</button>
              ) : (
                user.role === "admin" && <button onClick={() => patch.mutate({ status: "active" })}>Reativar</button>
              )}
              <button
                onClick={() => {
                  const alias = prompt("Novo alias", s.alias);
                  if (alias && alias !== s.alias) patch.mutate({ alias });
                }}
              >
                Renomear alias
              </button>
              <button onClick={() => refetch.mutate()}>Atualizar descritor</button>
              {s.type === "a2a" && <button onClick={() => rotate.mutate()}>Nova API key</button>}
              <button
                className="danger"
                onClick={() => confirm(`Remover ${s.namespace}/${s.alias}?`) && remove.mutate()}
              >
                Remover
              </button>
            </div>
          )
        }
      >
        {secret && <SecretBox label="Nova API key do agente" value={secret} onClose={() => setSecret("")} />}
        <ErrorText error={patch.error ?? refetch.error ?? rotate.error ?? remove.error} />
        <dl className="props">
          <dt>Status</dt>
          <dd>
            <StatusBadge status={s.status} /> {s.last_error && <span className="error">{s.last_error}</span>}
          </dd>
          <dt>Tipo</dt>
          <dd>{s.type.toUpperCase()}</dd>
          <dt>Endereço no gateway</dt>
          <dd>
            <code>{gateway_url}</code>
          </dd>
          <dt>URL real</dt>
          <dd>
            <code>{s.base_url}</code>
          </dd>
          <dt>Credencial de saída</dt>
          <dd>{has_outbound_auth ? "configurada" : "nenhuma"}</dd>
          <dt>Descrição</dt>
          <dd>{s.description || "-"}</dd>
        </dl>
      </Section>

      {s.type === "a2a" && (
        <Section title="Visão por agente">
          <AgentGraph serviceId={s.id} />
        </Section>
      )}
      {s.type !== "a2a" && (
        <Section title="Quem consome este serviço">
          <AgentGraph serviceId={s.id} />
        </Section>
      )}

      <Section title={`Descritor (${descriptor?.kind ?? "nenhum"}, versão ${descriptor?.protocol_version ?? "-"})`}>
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
          <summary>Descritor completo e histórico ({history.length} versões)</summary>
          <pre>{JSON.stringify(descriptor?.body, null, 2)}</pre>
          <ul>
            {history.map((h) => (
              <li key={h.id}>
                {new Date(h.fetched_at).toLocaleString("pt-BR")} · {h.hash.slice(0, 12)}
              </li>
            ))}
          </ul>
        </details>
      </Section>
    </>
  );
}
