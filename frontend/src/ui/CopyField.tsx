import { useState } from "react";
import { IconButton, Stack, Tooltip, Typography } from "@mui/material";
import ContentCopy from "@mui/icons-material/ContentCopy";
import Check from "@mui/icons-material/Check";
import { useTranslation } from "react-i18next";

/** Monospaced value (address, URL, secret) with a copy button; long values wrap. */
export function CopyField({ value }: { value: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <Stack direction="row" spacing={0.5} sx={{ alignItems: "center", minWidth: 0 }}>
      <Typography variant="mono" sx={{ wordBreak: "break-all", minWidth: 0 }}>
        {value}
      </Typography>
      <Tooltip title={copied ? t("common.copied") : t("common.copy")}>
        <IconButton
          size="small"
          aria-label={t("common.copy")}
          onClick={async () => {
            await navigator.clipboard.writeText(value);
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          }}
        >
          {copied ? <Check fontSize="small" color="success" /> : <ContentCopy fontSize="small" />}
        </IconButton>
      </Tooltip>
    </Stack>
  );
}
