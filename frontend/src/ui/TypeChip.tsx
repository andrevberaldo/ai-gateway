import { Chip, type ChipProps } from "@mui/material";
import { useTranslation } from "react-i18next";

const KNOWN = ["a2a", "mcp", "rest", "app", "user"] as const;
type KnownType = (typeof KNOWN)[number];
const isKnown = (t: string): t is KnownType => (KNOWN as readonly string[]).includes(t);

/** Service or client type, colored by kind (A2A, MCP, REST, client). */
export function TypeChip({ type, size = "small" }: { type: string; size?: ChipProps["size"] }) {
  const { t } = useTranslation();
  const color = type === "a2a" || type === "mcp" || type === "rest" ? type : "client";
  return (
    <Chip
      size={size}
      label={isKnown(type) ? t(`types.${type}`) : type}
      sx={{ bgcolor: `${color}.light`, color: `${color}.main`, borderRadius: 1.5, height: 22, fontSize: 11 }}
    />
  );
}
