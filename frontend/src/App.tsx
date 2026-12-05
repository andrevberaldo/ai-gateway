import { createContext, useContext } from "react";
import { NavLink, Navigate, Outlet, Route, Routes, useNavigate } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@mui/material";
import { api, ApiError, type User } from "./api";
import { ErrorText } from "./components/common";
import { LANGUAGES, toSupported } from "./i18n/languages";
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

function LanguageSelect() {
  const { t, i18n } = useTranslation();
  return (
    <select
      aria-label={t("common.language")}
      value={toSupported(i18n.language)}
      onChange={(e) => void i18n.changeLanguage(e.target.value)}
    >
      {LANGUAGES.map((lng) => (
        <option key={lng} value={lng}>
          {t(`languages.${lng}`)}
        </option>
      ))}
    </select>
  );
}

function Shell() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const me = useQuery({
    queryKey: ["me"],
    queryFn: () => api.get<User>("/api/v1/auth/me"),
    retry: false,
  });
  if (me.isLoading) return <p className="page">{t("common.loading")}</p>;
  if (me.error instanceof ApiError && me.error.status === 401) return <Navigate to="/login" replace />;
  if (me.error)
    return (
      <div className="page">
        <ErrorText error={me.error} />
      </div>
    );
  const user = me.data!;

  const logout = async () => {
    await api.post("/api/v1/auth/logout");
    qc.clear();
    navigate("/login");
  };

  return (
    <UserContext.Provider value={user}>
      <header className="topbar">
        <strong>{t("common.appName")}</strong>
        <nav>
          <NavLink to="/services">{t("nav.services")}</NavLink>
          <NavLink to="/graph">{t("nav.graph")}</NavLink>
          <NavLink to="/connections">{t("nav.connections")}</NavLink>
          <NavLink to="/clients">{t("nav.clients")}</NavLink>
          <NavLink to="/calls">{t("nav.calls")}</NavLink>
          {user.role === "admin" && <NavLink to="/tokens">{t("nav.tokens")}</NavLink>}
          {user.role === "admin" && <NavLink to="/users">{t("nav.users")}</NavLink>}
        </nav>
        <span className="muted">
          <LanguageSelect /> {user.email} ({user.handle}) <Button size="small" variant="outlined" onClick={logout}>{t("common.signOut")}</Button>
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
