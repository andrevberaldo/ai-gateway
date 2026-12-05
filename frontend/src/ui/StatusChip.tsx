import { Box, Chip } from "@mui/material";
import { useTranslation } from "react-i18next";

const STATUSES = ["pending", "active", "unhealthy", "disabled", "inactive"] as const;
type KnownStatus = (typeof STATUSES)[number];
const isKnown = (s: string): s is KnownStatus => (STATUSES as readonly string[]).includes(s);

const TONE: Record<KnownStatus, "success" | "warning" | "error" | "grey"> = {
  active: "success",
  pending: "warning",
  unhealthy: "error",
  disabled: "grey",
  inactive: "grey",
};

/** Status with a colored dot: green active, amber pending, red down, grey off. */
export function StatusChip({ status }: { status: string }) {
  const { t } = useTranslation();
  const tone = isKnown(status) ? TONE[status] : "grey";
  const fg = tone === "grey" ? "text.secondary" : `${tone}.dark`;
  const bg = tone === "grey" ? "action.hover" : `${tone}.light`;
  return (
    <Chip
      size="small"
      icon={<Box component="span" sx={{ width: 6, height: 6, borderRadius: "50%", bgcolor: tone === "grey" ? "grey.500" : `${tone}.main` }} />}
      label={isKnown(status) ? t(`status.${status}`) : status}
      sx={[
        { bgcolor: bg, color: fg, height: 22, fontSize: 12, fontWeight: 500, "& .MuiChip-icon": { ml: 1, mr: -0.25 } },
        // On dark surfaces the soft background is dark, so the text uses the bright tone.
        (theme) => (tone === "grey" ? {} : theme.applyStyles("dark", { color: `${tone}.main` })),
      ]}
    />
  );
}
