import type { ReactNode } from "react";
import { Link as RouterLink, useNavigate } from "react-router";
import {
  Box,
  Card,
  CardActionArea,
  Paper,
  Skeleton,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
  useMediaQuery,
  useTheme,
} from "@mui/material";
import { RowActions, type RowAction } from "./RowActions";

export interface Column<T> {
  key: string;
  header: ReactNode;
  render: (row: T) => ReactNode;
  width?: number | string;
  align?: "left" | "right";
}

// A new row fades in from the primary tint (skipped with reduced motion).
const flash = {
  animation: "rowFlash 2s ease-out",
  "@keyframes rowFlash": {
    from: { backgroundColor: "rgba(var(--mui-palette-primary-mainChannel) / 0.18)" },
    to: { backgroundColor: "transparent" },
  },
  "@media (prefers-reduced-motion: reduce)": { animation: "none" },
};

/** What a row shows as a card on phones. */
export interface CardView {
  title: ReactNode;
  subtitle?: ReactNode;
  /** Small line under the subtitle: chips, times, counts. */
  meta?: ReactNode;
  /** Top right corner, usually a status chip. */
  trailing?: ReactNode;
}

/**
 * A list that is a table on desktop and a stack of cards on phones.
 * Rows open `href` when given, and `actions` go in a "⋮" menu on both layouts.
 */
export function DataList<T>({
  rows,
  loading,
  columns,
  rowKey,
  card,
  href,
  onRowClick,
  actions,
  empty,
  layout = "auto",
  label,
  highlight,
}: {
  rows: T[] | undefined;
  loading?: boolean;
  columns: Column<T>[];
  rowKey: (row: T) => string | number;
  card: (row: T) => CardView;
  href?: (row: T) => string;
  /** Called when a row is tapped, for rows that open a sheet instead of a page. */
  onRowClick?: (row: T) => void;
  actions?: (row: T) => RowAction[];
  empty: ReactNode;
  /** "cards" keeps the card layout on every screen size (e.g. inside a side panel). */
  layout?: "auto" | "cards";
  label?: string;
  /** Rows to flash briefly, such as calls that just arrived. */
  highlight?: (row: T) => boolean;
}) {
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  const navigate = useNavigate();
  const asTable = desktop && layout === "auto";

  if (loading && !rows) {
    return (
      <Stack spacing={1} aria-busy>
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} variant="rounded" height={asTable ? 44 : 76} />
        ))}
      </Stack>
    );
  }
  if (!rows?.length) {
    return <Paper variant="outlined">{empty}</Paper>;
  }

  if (asTable) {
    return (
      <TableContainer component={Paper} variant="outlined">
        <Table aria-label={label}>
          <TableHead>
            <TableRow>
              {columns.map((c) => (
                <TableCell key={c.key} align={c.align} sx={{ width: c.width }}>
                  {c.header}
                </TableCell>
              ))}
              {actions && <TableCell sx={{ width: 56 }} />}
            </TableRow>
          </TableHead>
          <TableBody>
            {rows.map((row) => {
              const to = href?.(row);
              const open = to ? () => navigate(to) : onRowClick ? () => onRowClick(row) : undefined;
              return (
                <TableRow
                  key={rowKey(row)}
                  hover={!!open}
                  onClick={open}
                  sx={[
                    { cursor: open ? "pointer" : undefined, "&:last-child td": { borderBottom: 0 } },
                    !!highlight?.(row) && flash,
                  ]}
                >
                  {columns.map((c) => (
                    <TableCell key={c.key} align={c.align}>
                      {c.render(row)}
                    </TableCell>
                  ))}
                  {actions && (
                    <TableCell align="right" sx={{ py: 0 }}>
                      <RowActions actions={actions(row)} />
                    </TableCell>
                  )}
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </TableContainer>
    );
  }

  return (
    <Stack spacing={1} component="ul" aria-label={label} sx={{ listStyle: "none", p: 0, m: 0 }}>
      {rows.map((row) => {
        const view = card(row);
        const to = href?.(row);
        const body = (
          <Box sx={{ p: 1.5, pr: actions ? 0.5 : 1.5, minWidth: 0 }}>
            <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
              <Typography variant="body1" noWrap sx={{ fontWeight: 600, flexGrow: 1, minWidth: 0 }}>
                {view.title}
              </Typography>
              {view.trailing}
            </Stack>
            {view.subtitle && (
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25, overflowWrap: "anywhere" }}>
                {view.subtitle}
              </Typography>
            )}
            {view.meta && (
              <Stack
                direction="row"
                spacing={1}
                sx={{ mt: 1, alignItems: "center", flexWrap: "wrap", rowGap: 0.5, color: "text.secondary", fontSize: 12 }}
              >
                {view.meta}
              </Stack>
            )}
          </Box>
        );
        return (
          <Card
            component="li"
            key={rowKey(row)}
            variant="outlined"
            sx={[{ display: "flex", alignItems: "center" }, !!highlight?.(row) && flash]}
          >
            {to ? (
              <CardActionArea component={RouterLink} to={to} sx={{ flexGrow: 1, minWidth: 0 }}>
                {body}
              </CardActionArea>
            ) : onRowClick ? (
              <CardActionArea onClick={() => onRowClick(row)} sx={{ flexGrow: 1, minWidth: 0 }}>
                {body}
              </CardActionArea>
            ) : (
              <Box sx={{ flexGrow: 1, minWidth: 0 }}>{body}</Box>
            )}
            {actions && (
              <Box sx={{ pr: 0.5 }}>
                <RowActions actions={actions(row)} />
              </Box>
            )}
          </Card>
        );
      })}
    </Stack>
  );
}
