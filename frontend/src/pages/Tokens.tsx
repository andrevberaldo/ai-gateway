import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type RegistrationToken, type ServiceType } from "../api";
import { ErrorText, SecretBox, Section } from "../components/common";

const TYPES: ServiceType[] = ["a2a", "mcp", "rest"];

export function TokensPage() {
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
    <Section title="Tokens de registro">
      {secret && <SecretBox label="Token de registro" value={secret} onClose={() => setSecret("")} />}
      <div className="row">
        <input
          placeholder="descrição"
          value={form.description}
          onChange={(e) => setForm({ ...form, description: e.target.value })}
        />
        {TYPES.map((t) => (
          <label key={t}>
            <input
              type="checkbox"
              checked={form.allowed_types.includes(t)}
              onChange={() =>
                setForm({
                  ...form,
                  allowed_types: form.allowed_types.includes(t)
                    ? form.allowed_types.filter((x) => x !== t)
                    : [...form.allowed_types, t],
                })
              }
            />{" "}
            {t.toUpperCase()}
          </label>
        ))}
        <label>
          <input type="checkbox" checked={form.auto_approve} onChange={(e) => setForm({ ...form, auto_approve: e.target.checked })} />{" "}
          aprovação automática
        </label>
        <label>
          <input type="checkbox" checked={form.single_use} onChange={(e) => setForm({ ...form, single_use: e.target.checked })} />{" "}
          uso único
        </label>
        <label>
          validade (h){" "}
          <input
            type="number"
            min={0}
            value={form.expires_in_hours}
            onChange={(e) => setForm({ ...form, expires_in_hours: Number(e.target.value) })}
          />
        </label>
        <button disabled={!form.allowed_types.length} onClick={() => create.mutate()}>
          Gerar token
        </button>
      </div>
      <ErrorText error={create.error ?? revoke.error ?? tokens.error} />
      <table>
        <thead>
          <tr>
            <th>Descrição</th>
            <th>Tipos</th>
            <th>Aprovação</th>
            <th>Uso</th>
            <th>Expira</th>
            <th>Situação</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {tokens.data?.map((t) => (
            <tr key={t.id}>
              <td>{t.description}</td>
              <td>{t.allowed_types.join(", ")}</td>
              <td>{t.auto_approve ? "automática" : "manual"}</td>
              <td>{t.single_use ? "único" : "múltiplo"}</td>
              <td>{t.expires_at ? new Date(t.expires_at).toLocaleString("pt-BR") : "nunca"}</td>
              <td>{t.revoked_at ? "revogado" : t.used_at && t.single_use ? "usado" : "válido"}</td>
              <td>{!t.revoked_at && <button onClick={() => revoke.mutate(t.id)}>Revogar</button>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
