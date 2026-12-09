import { Chip, type ChipProps } from "@mui/material";
import PublicIcon from "@mui/icons-material/Public";
import LockOutlined from "@mui/icons-material/LockOutlined";
import { useTranslation } from "react-i18next";

/** Public (reachable from the internet through the gateway) or private (private network only). */
export function VisibilityChip({ isPublic, size = "small" }: { isPublic: boolean; size?: ChipProps["size"] }) {
  const { t } = useTranslation();
  return (
    <Chip
      size={size}
      variant="outlined"
      icon={isPublic ? <PublicIcon /> : <LockOutlined />}
      label={isPublic ? t("visibility.public") : t("visibility.private")}
      color={isPublic ? "primary" : "default"}
      sx={{ borderRadius: 1.5, height: 22, fontSize: 11, "& .MuiChip-icon": { fontSize: 14 } }}
    />
  );
}
