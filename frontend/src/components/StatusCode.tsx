import { Typography } from "@mui/material";

/** HTTP status of a call: green 2xx/3xx, amber 4xx, red 5xx. */
export function StatusCode({ code }: { code: number }) {
  return (
    <Typography
      variant="mono"
      sx={{ color: code >= 500 ? "error.main" : code >= 400 ? "warning.dark" : "success.dark", fontWeight: 600 }}
    >
      {code}
    </Typography>
  );
}
