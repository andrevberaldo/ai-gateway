import type { ReactNode } from "react";
import { Box, Drawer, IconButton, Stack, SwipeableDrawer, Typography, useMediaQuery, useTheme } from "@mui/material";
import Close from "@mui/icons-material/Close";
import { useTranslation } from "react-i18next";

/** A panel that slides up from the bottom on phones and in from the right on larger screens. */
export function ResponsiveSheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const theme = useTheme();
  const phone = useMediaQuery(theme.breakpoints.down("md"));
  const header = (
    <Stack direction="row" sx={{ alignItems: "center", px: 2, pt: phone ? 0.5 : 2, pb: 1 }}>
      <Typography variant="h3" component="h2" sx={{ flexGrow: 1 }}>
        {title}
      </Typography>
      <IconButton aria-label={t("common.close")} onClick={onClose}>
        <Close />
      </IconButton>
    </Stack>
  );
  if (phone) {
    return (
      <SwipeableDrawer
        anchor="bottom"
        open={open}
        onClose={onClose}
        onOpen={() => {}}
        disableSwipeToOpen
        slotProps={{ paper: { sx: { borderTopLeftRadius: 16, borderTopRightRadius: 16, maxHeight: "90svh" } } }}
      >
        <Box sx={{ width: 36, height: 4, borderRadius: 2, bgcolor: "grey.300", mx: "auto", mt: 1 }} />
        {header}
        <Box sx={{ px: 2, pb: "calc(16px + env(safe-area-inset-bottom))", overflowY: "auto" }}>{children}</Box>
      </SwipeableDrawer>
    );
  }
  return (
    <Drawer anchor="right" open={open} onClose={onClose} slotProps={{ paper: { sx: { width: 420 } } }}>
      {header}
      <Box sx={{ px: 2, pb: 2, overflowY: "auto" }}>{children}</Box>
    </Drawer>
  );
}
