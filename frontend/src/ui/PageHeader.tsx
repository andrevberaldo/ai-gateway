import type { ReactNode } from "react";
import { Box, Stack, Typography, useMediaQuery, useTheme } from "@mui/material";

/**
 * Page title with an optional subtitle and actions. On phones the title is hidden,
 * because the app bar already shows it.
 */
export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  // Nothing to show on phones but the (floating) actions: take no space.
  if (!desktop && !subtitle) return <>{actions}</>;
  return (
    <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ alignItems: { sm: "center" }, mb: { xs: subtitle ? 2 : 0, md: 2 } }}>
      <Box sx={{ flexGrow: 1, minWidth: 0 }}>
        <Typography variant="h2" component="h1" sx={{ display: { xs: "none", md: "block" } }}>
          {title}
        </Typography>
        {subtitle && (
          <Typography variant="body2" sx={{ color: "text.secondary", mt: 0.5 }}>
            {subtitle}
          </Typography>
        )}
      </Box>
      {actions && (
        <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap", rowGap: 1 }}>
          {actions}
        </Stack>
      )}
    </Stack>
  );
}
