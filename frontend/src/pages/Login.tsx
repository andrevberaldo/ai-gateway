import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Box, Button, Card, CardContent, Stack, TextField, Typography } from "@mui/material";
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
    <Box sx={{ minHeight: "100svh", display: "grid", placeItems: "center", px: 2 }}>
      <Card sx={{ width: "100%", maxWidth: 380 }}>
        <CardContent sx={{ p: { xs: 3, sm: 4 } }}>
          <Stack component="form" spacing={2} onSubmit={submit}>
            <Typography variant="h1" sx={{ textAlign: "center", mb: 1 }}>
              {t("common.appName")}
            </Typography>
            <TextField
              label={t("login.email")}
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
              autoFocus
              fullWidth
            />
            <TextField
              label={t("login.password")}
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              fullWidth
            />
            <ErrorText error={error} />
            <Button type="submit" variant="contained" size="large" fullWidth>
              {t("login.submit")}
            </Button>
          </Stack>
        </CardContent>
      </Card>
    </Box>
  );
}
