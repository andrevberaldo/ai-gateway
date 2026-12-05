import { createContext, useContext } from "react";
import { NavLink, Navigate, Outlet, Route, Routes, useNavigate } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type User } from "./api";
import { LoginPage } from "./pages/Login";
import { ServicesPage } from "./pages/Services";
import { ServiceDetailPage } from "./pages/ServiceDetail";
import { GlobalGraphPage } from "./pages/GlobalGraph";
import { ConnectionsPage } from "./pages/Connections";
import { ClientsPage } from "./pages/Clients";
import { CallsPage } from "./pages/Calls";
import { TokensPage } from "./pages/Tokens";
import { UsersPage } from "./pages/Users";

const UserContext = createContext<User | null>(null);
export const useUser = () => useContext(UserContext)!;

function Shell() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const me = useQuery({
    queryKey: ["me"],
    queryFn: () => api.get<User>("/api/v1/auth/me"),
    retry: false,
  });
  if (me.isLoading) return <p className="page">Carregando...</p>;
  if (me.error instanceof ApiError && me.error.status === 401) return <Navigate to="/login" replace />;
  if (me.error) return <p className="page error">{(me.error as Error).message}</p>;
  const user = me.data!;

  const logout = async () => {
    await api.post("/api/v1/auth/logout");
    qc.clear();
    navigate("/login");
  };

  return (
    <UserContext.Provider value={user}>
      <header className="topbar">
        <strong>AI Gateway</strong>
        <nav>
          <NavLink to="/services">Serviços</NavLink>
          <NavLink to="/graph">Grafo</NavLink>
          <NavLink to="/connections">Conexões</NavLink>
          <NavLink to="/clients">Clientes</NavLink>
          <NavLink to="/calls">Chamadas</NavLink>
          {user.role === "admin" && <NavLink to="/tokens">Tokens</NavLink>}
          {user.role === "admin" && <NavLink to="/users">Usuários</NavLink>}
        </nav>
        <span className="muted">
          {user.email} ({user.handle}) <button onClick={logout}>Sair</button>
        </span>
      </header>
      <main className="page">
        <Outlet />
      </main>
    </UserContext.Provider>
  );
}

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<Shell />}>
        <Route index element={<Navigate to="/services" replace />} />
        <Route path="/services" element={<ServicesPage />} />
        <Route path="/services/:id" element={<ServiceDetailPage />} />
        <Route path="/graph" element={<GlobalGraphPage />} />
        <Route path="/connections" element={<ConnectionsPage />} />
        <Route path="/clients" element={<ClientsPage />} />
        <Route path="/calls" element={<CallsPage />} />
        <Route path="/tokens" element={<TokensPage />} />
        <Route path="/users" element={<UsersPage />} />
      </Route>
    </Routes>
  );
}
