import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ref, type Client } from "../api";
import { ErrorText, SecretBox, Section, StatusBadge } from "../components/common";

/** Clientes externos: apps ou usuários que consomem serviços com API key própria. */
export function ClientsPage() {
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
    <Section title="Clientes externos">
      {secret && <SecretBox label="API key do cliente" value={secret} onClose={() => setSecret("")} />}
      <div className="row">
        <input placeholder="alias" value={form.alias} onChange={(e) => setForm({ ...form, alias: e.target.value })} />
        <input placeholder="nome" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        <select value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}>
          <option value="app">App</option>
          <option value="user">Usuário</option>
        </select>
        <button disabled={!form.alias} onClick={() => create.mutate()}>
          Cadastrar cliente
        </button>
      </div>
      <ErrorText error={create.error ?? rotate.error ?? toggle.error ?? remove.error ?? clients.error} />
      <table>
        <thead>
          <tr>
            <th>Endereço</th>
            <th>Nome</th>
            <th>Tipo</th>
            <th>Status</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {clients.data?.map((c) => (
            <tr key={c.id}>
              <td>{ref(c)}</td>
              <td>{c.name}</td>
              <td>{c.kind}</td>
              <td>
                <StatusBadge status={c.status} />
              </td>
              <td className="row">
                <button onClick={() => rotate.mutate(c.id)}>Nova API key</button>
                <button onClick={() => toggle.mutate(c)}>{c.status === "active" ? "Desativar" : "Ativar"}</button>
                <button className="danger" onClick={() => confirm(`Remover ${ref(c)}?`) && remove.mutate(c.id)}>
                  Remover
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
