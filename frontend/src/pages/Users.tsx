import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type User } from "../api";
import { ErrorText, Section } from "../components/common";

export function UsersPage() {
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
    <Section title="Usuários">
      <p className="muted">O handle é o namespace do usuário: os serviços dele ficam em /s/handle/alias.</p>
      <div className="row">
        <input placeholder="e-mail" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
        <input placeholder="handle" value={form.handle} onChange={(e) => setForm({ ...form, handle: e.target.value })} />
        <input
          type="password"
          placeholder="senha (8+)"
          value={form.password}
          onChange={(e) => setForm({ ...form, password: e.target.value })}
        />
        <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
          <option value="user">Usuário</option>
          <option value="admin">Admin</option>
        </select>
        <button onClick={() => create.mutate()}>Criar usuário</button>
      </div>
      <ErrorText error={create.error ?? users.error} />
      <table>
        <thead>
          <tr>
            <th>E-mail</th>
            <th>Namespace</th>
            <th>Papel</th>
          </tr>
        </thead>
        <tbody>
          {users.data?.map((u) => (
            <tr key={u.id}>
              <td>{u.email}</td>
              <td>{u.handle}</td>
              <td>{u.role}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
