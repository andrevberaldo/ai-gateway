import { useState, type FormEvent } from "react";
import { Link } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Service, type ServiceType } from "../api";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";

export function ServicesPage() {
  const [type, setType] = useState("");
  const services = useQuery({
    queryKey: ["services", type],
    queryFn: () => api.get<Service[]>(`/api/v1/services${type ? `?type=${type}` : ""}`),
  });
  const [adding, setAdding] = useState(false);

  return (
    <>
      <Section
        title="Serviços"
        actions={
          <div className="row">
            <select value={type} onChange={(e) => setType(e.target.value)}>
              <option value="">Todos os tipos</option>
              <option value="a2a">Agentes A2A</option>
              <option value="mcp">MCP</option>
              <option value="rest">REST</option>
            </select>
            <button onClick={() => setAdding(!adding)}>{adding ? "Cancelar" : "Cadastrar serviço"}</button>
          </div>
        }
      >
        {adding && <RegisterForm onDone={() => setAdding(false)} />}
        <ErrorText error={services.error} />
        <table>
          <thead>
            <tr>
              <th>Endereço</th>
              <th>Nome</th>
              <th>Tipo</th>
              <th>Status</th>
              <th>Visto em</th>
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
                <td>{s.type.toUpperCase()}</td>
                <td>
                  <StatusBadge status={s.status} />
                </td>
                <td>{s.last_seen_at ? new Date(s.last_seen_at).toLocaleString("pt-BR") : "-"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

/** Cadastro manual, para MCPs e APIs de terceiros que não se registram sozinhos. */
function RegisterForm({ onDone }: { onDone: () => void }) {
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

  if (apiKey) return <SecretBox label="API key do agente" value={apiKey} onClose={onDone} />;

  return (
    <form
      className="form-grid"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label>
        Tipo
        <select value={form.type} onChange={set("type")}>
          <option value="a2a">Agente A2A</option>
          <option value="mcp">MCP</option>
          <option value="rest">REST</option>
        </select>
      </label>
      <label>
        Alias
        <input value={form.alias} onChange={set("alias")} placeholder="faturamento" required />
      </label>
      <label>
        URL {form.type === "mcp" ? "(endpoint Streamable HTTP)" : "base"}
        <input value={form.url} onChange={set("url")} placeholder="https://..." required />
      </label>
      {form.type === "rest" && (
        <label>
          URL do OpenAPI (obrigatória)
          <input value={form.descriptor_url} onChange={set("descriptor_url")} required />
        </label>
      )}
      <label>
        Credencial que o gateway usa
        <select value={form.authKind} onChange={set("authKind")}>
          <option value="">Nenhuma</option>
          <option value="bearer">Bearer token</option>
          <option value="header">Header personalizado</option>
        </select>
      </label>
      {form.authKind === "header" && (
        <label>
          Nome do header
          <input value={form.header_name} onChange={set("header_name")} required />
        </label>
      )}
      {form.authKind && (
        <label>
          Valor
          <input type="password" value={form.value} onChange={set("value")} required />
        </label>
      )}
      <div>
        <button type="submit" disabled={create.isPending}>
          {create.isPending ? "Validando descritor..." : "Cadastrar"}
        </button>
        <ErrorText error={create.error} />
      </div>
    </form>
  );
}
