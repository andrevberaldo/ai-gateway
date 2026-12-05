// The panel's design system on top of Material UI: neutral surfaces, an indigo
// brand color, color only where it carries meaning (service type and status),
// thin borders instead of shadows, and light and dark color schemes.
import { createTheme } from "@mui/material/styles";
import type { Localization } from "@mui/material/locale";

export const MONO_FONT = '"JetBrains Mono Variable", ui-monospace, SFMono-Regular, Menlo, monospace';
const SANS_FONT = '"Inter Variable", system-ui, -apple-system, "Segoe UI", sans-serif';

const zinc = {
  50: "#fafafa",
  100: "#f4f4f5",
  200: "#e4e4e7",
  300: "#d4d4d8",
  400: "#a1a1aa",
  500: "#71717a",
  600: "#52525b",
  700: "#3f3f46",
  800: "#27272a",
  900: "#18181b",
  950: "#09090b",
};

export function buildTheme(locale: Localization) {
  return createTheme(
    {
      cssVariables: { colorSchemeSelector: "data-color-scheme" },
      colorSchemes: {
        light: {
          palette: {
            primary: { main: "#4f46e5", dark: "#4338ca", light: "#818cf8", contrastText: "#ffffff" },
            success: { main: "#16a34a", dark: "#166534", light: "#dcfce7" },
            warning: { main: "#d97706", dark: "#92400e", light: "#fef3c7" },
            error: { main: "#dc2626", dark: "#991b1b", light: "#fee2e2" },
            info: { main: "#2563eb", dark: "#1e40af", light: "#dbeafe" },
            grey: zinc,
            background: { default: zinc[50], paper: "#ffffff" },
            text: { primary: zinc[900], secondary: zinc[600] },
            divider: zinc[200],
            a2a: { main: "#1d4ed8", light: "#dbeafe", contrastText: "#ffffff" },
            mcp: { main: "#0f766e", light: "#ccfbf1", contrastText: "#ffffff" },
            rest: { main: "#b45309", light: "#fef3c7", contrastText: "#ffffff" },
            client: { main: "#6d28d9", light: "#ede9fe", contrastText: "#ffffff" },
          },
        },
        dark: {
          palette: {
            primary: { main: "#818cf8", dark: "#6366f1", light: "#a5b4fc", contrastText: zinc[950] },
            success: { main: "#4ade80", dark: "#22c55e", light: "#14532d" },
            warning: { main: "#fbbf24", dark: "#f59e0b", light: "#78350f" },
            error: { main: "#f87171", dark: "#ef4444", light: "#7f1d1d" },
            info: { main: "#60a5fa", dark: "#3b82f6", light: "#1e3a8a" },
            grey: zinc,
            background: { default: zinc[950], paper: zinc[900] },
            text: { primary: zinc[50], secondary: zinc[400] },
            divider: zinc[800],
            a2a: { main: "#60a5fa", light: "#1e3a8a", contrastText: zinc[950] },
            mcp: { main: "#2dd4bf", light: "#134e4a", contrastText: zinc[950] },
            rest: { main: "#fbbf24", light: "#78350f", contrastText: zinc[950] },
            client: { main: "#a78bfa", light: "#4c1d95", contrastText: zinc[950] },
          },
        },
      },
      breakpoints: { values: { xs: 0, sm: 640, md: 768, lg: 1024, xl: 1280 } },
      shape: { borderRadius: 8 },
      typography: {
        fontFamily: SANS_FONT,
        fontSize: 14,
        h1: { fontSize: "1.5rem", fontWeight: 700, letterSpacing: "-0.01em" },
        h2: { fontSize: "1.25rem", fontWeight: 700, letterSpacing: "-0.01em" },
        h3: { fontSize: "1rem", fontWeight: 600 },
        button: { textTransform: "none", fontWeight: 600 },
        mono: { fontFamily: MONO_FONT, fontSize: "0.8125rem" },
      },
      components: {
        MuiCssBaseline: {
          styleOverrides: {
            // Inputs at 16px on phones keep iOS from zooming in on focus.
            "@media (max-width: 767px)": { "input, select, textarea": { fontSize: "16px !important" } },
          },
        },
        MuiTypography: { defaultProps: { variantMapping: { mono: "span" } } },
        MuiButton: {
          defaultProps: { disableElevation: true },
          styleOverrides: {
            root: ({ theme }) => ({ [theme.breakpoints.down("md")]: { minHeight: 44 } }),
          },
        },
        MuiIconButton: {
          styleOverrides: {
            root: ({ theme }) => ({ [theme.breakpoints.down("md")]: { minWidth: 44, minHeight: 44 } }),
          },
        },
        MuiCard: { defaultProps: { variant: "outlined" } },
        MuiPaper: {
          styleOverrides: {
            outlined: ({ theme }) => ({ borderColor: theme.vars.palette.divider }),
          },
        },
        MuiChip: { styleOverrides: { root: { fontWeight: 600 } } },
        MuiTableCell: {
          styleOverrides: {
            head: ({ theme }) => ({ fontWeight: 600, color: theme.vars.palette.text.secondary }),
          },
        },
        MuiDialog: { defaultProps: { fullWidth: true, maxWidth: "xs" } },
      },
    },
    locale,
  );
}
