import type { ReactNode } from "react";
import { Alert, Button, Card, CardContent, Stack, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../i18n/format";
import { CopyField, StatusChip } from "../ui";

/** Shows a secret only once, with a copy button. */
export function SecretBox({ label, value, onClose }: { label: string; value: string; onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <Alert
      severity="info"
      sx={{ mb: 2, "& .MuiAlert-message": { minWidth: 0, flexGrow: 1 } }}
      action={
        <Button color="inherit" size="small" onClick={onClose}>
          {t("common.close")}
        </Button>
      }
    >
      <Typography sx={{ fontWeight: 600 }}>{label}</Typography>
      <Typography variant="body2">{t("common.copyNow")}</Typography>
      <CopyField value={value} />
    </Alert>
  );
}

export const StatusBadge = StatusChip;

export function Section({ title, children, actions }: { title: ReactNode; children: ReactNode; actions?: ReactNode }) {
  return (
    <Card component="section">
      <CardContent sx={{ p: { xs: 2, md: 3 }, "&:last-child": { pb: { xs: 2, md: 3 } } }}>
        <Stack
          direction={{ xs: "column", sm: "row" }}
          spacing={1.5}
          sx={{ alignItems: { sm: "center" }, mb: 2 }}
        >
          <Typography variant="h2" sx={{ flexGrow: 1, fontSize: "1.125rem" }}>
            {title}
          </Typography>
          {actions && (
            <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap", rowGap: 1, alignItems: "center" }}>
              {actions}
            </Stack>
          )}
        </Stack>
        {children}
      </CardContent>
    </Card>
  );
}

export function ErrorText({ error }: { error: unknown }) {
  // Subscribe to language changes so the message re-renders translated.
  useTranslation();
  if (!error) return null;
  return (
    <Alert severity="error" sx={{ mb: 2 }}>
      {errorMessage(error)}
    </Alert>
  );
}
