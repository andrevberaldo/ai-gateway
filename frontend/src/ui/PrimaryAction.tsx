import type { ReactElement } from "react";
import { Button, Fab, useMediaQuery, useTheme } from "@mui/material";

/**
 * The page's main action: a button in the header on desktop, a floating button
 * above the bottom navigation on phones.
 */
export function PrimaryAction({ label, icon, onClick }: { label: string; icon: ReactElement; onClick: () => void }) {
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  if (desktop) {
    return (
      <Button variant="contained" startIcon={icon} onClick={onClick}>
        {label}
      </Button>
    );
  }
  return (
    <Fab
      color="primary"
      aria-label={label}
      onClick={onClick}
      sx={{
        position: "fixed",
        right: 16,
        bottom: "calc(56px + 16px + env(safe-area-inset-bottom))",
        zIndex: (th) => th.zIndex.appBar + 1,
      }}
    >
      {icon}
    </Fab>
  );
}
