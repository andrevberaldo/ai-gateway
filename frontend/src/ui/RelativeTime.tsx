import { Tooltip } from "@mui/material";
import { useTranslation } from "react-i18next";
import { formatDateTime, formatRelative } from "../i18n/format";

/** "5 minutes ago", with the full date and time on hover and for screen readers. */
export function RelativeTime({ iso }: { iso: string }) {
  useTranslation(); // re-render on language change
  const full = formatDateTime(iso);
  return (
    <Tooltip title={full}>
      <time dateTime={iso} aria-label={full}>
        {formatRelative(iso)}
      </time>
    </Tooltip>
  );
}
