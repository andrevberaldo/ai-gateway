import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../api";
import { ErrorText } from "../components/common";

export function LoginPage() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<unknown>(null);
  const { t } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      await api.post("/api/v1/auth/login", { email, password });
      await qc.invalidateQueries({ queryKey: ["me"] });
      navigate("/services");
    } catch (err) {
      setError(err);
    }
  };

  return (
    <form className="login card" onSubmit={submit}>
      <h1>{t("common.appName")}</h1>
      <label>
        {t("login.email")}
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus />
      </label>
      <label>
        {t("login.password")}
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      </label>
      <ErrorText error={error} />
      <button type="submit">{t("login.submit")}</button>
    </form>
  );
}
