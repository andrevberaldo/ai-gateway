import type { ReactNode } from "react";
import { Box, Stack, Typography } from "@mui/material";
import InboxOutlined from "@mui/icons-material/InboxOutlined";

/** Placeholder for an empty list: icon, one line and an optional action. */
export function EmptyState({
  title,
  description,
  action,
  icon = <InboxOutlined fontSize="large" />,
}: {
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  icon?: ReactNode;
}) {
  return (
    <Stack spacing={1} sx={{ alignItems: "center", textAlign: "center", py: 5, px: 2, color: "text.secondary" }}>
      <Box sx={{ color: "grey.400" }}>{icon}</Box>
      <Typography variant="body1" sx={{ color: "text.primary", fontWeight: 600 }}>
        {title}
      </Typography>
      {description && <Typography variant="body2">{description}</Typography>}
      {action && <Box sx={{ pt: 1 }}>{action}</Box>}
    </Stack>
  );
}
