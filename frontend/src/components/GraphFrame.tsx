import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Box, IconButton, Paper, Stack, Tooltip, Typography } from "@mui/material";
import Fullscreen from "@mui/icons-material/Fullscreen";
import FullscreenExit from "@mui/icons-material/FullscreenExit";

/**
 * Box around a React Flow graph with a full-screen toggle. The graph is
 * re-mounted when the size changes, so it fits the view again.
 */
export function GraphFrame({
  title,
  height,
  children,
}: {
  title: string;
  height: { xs: string | number; md: string | number };
  children: (fullscreen: boolean) => ReactNode;
}) {
  const { t } = useTranslation();
  const [fullscreen, setFullscreen] = useState(false);

  useEffect(() => {
    if (!fullscreen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setFullscreen(false);
    document.addEventListener("keydown", onKey);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
    };
  }, [fullscreen]);

  const toggle = (
    <Tooltip title={fullscreen ? t("graph.exitFullscreen") : t("graph.fullscreen")}>
      <IconButton
        onClick={() => setFullscreen(!fullscreen)}
        aria-label={fullscreen ? t("graph.exitFullscreen") : t("graph.fullscreen")}
        sx={{ bgcolor: "background.paper", border: 1, borderColor: "divider", "&:hover": { bgcolor: "background.paper" } }}
      >
        {fullscreen ? <FullscreenExit /> : <Fullscreen />}
      </IconButton>
    </Tooltip>
  );

  if (fullscreen) {
    return (
      <Box
        role="dialog"
        aria-modal
        aria-label={title}
        sx={{
          position: "fixed",
          inset: 0,
          zIndex: (th) => th.zIndex.modal,
          bgcolor: "background.default",
          display: "flex",
          flexDirection: "column",
          pt: "env(safe-area-inset-top)",
          pb: "env(safe-area-inset-bottom)",
        }}
      >
        <Stack direction="row" sx={{ alignItems: "center", px: 2, py: 1, borderBottom: 1, borderColor: "divider" }}>
          <Typography variant="subtitle1" sx={{ flexGrow: 1, fontWeight: 600 }} noWrap>
            {title}
          </Typography>
          {toggle}
        </Stack>
        <Box sx={{ flexGrow: 1, minHeight: 0 }}>{children(true)}</Box>
      </Box>
    );
  }

  return (
    <Paper variant="outlined" sx={{ position: "relative", height, overflow: "hidden" }}>
      {children(false)}
      <Box sx={{ position: "absolute", top: 8, right: 8, zIndex: 5 }}>{toggle}</Box>
    </Paper>
  );
}
