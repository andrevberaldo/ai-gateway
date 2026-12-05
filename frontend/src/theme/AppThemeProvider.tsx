import { useMemo, type ReactNode } from "react";
import { CssBaseline, ThemeProvider } from "@mui/material";
import { enUS, ptBR } from "@mui/material/locale";
import { useTranslation } from "react-i18next";
import "@fontsource-variable/inter";
import "@fontsource-variable/jetbrains-mono";
import { toSupported } from "../i18n/languages";
import { buildTheme } from "./theme";

/** Theme follows the panel language (MUI's built-in texts) and the system color scheme. */
export function AppThemeProvider({ children }: { children: ReactNode }) {
  const { i18n } = useTranslation();
  const lang = toSupported(i18n.language);
  const theme = useMemo(() => buildTheme(lang === "pt-BR" ? ptBR : enUS), [lang]);
  return (
    <ThemeProvider theme={theme} defaultMode="system">
      <CssBaseline />
      {children}
    </ThemeProvider>
  );
}
