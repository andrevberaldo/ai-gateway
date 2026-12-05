import { useState } from "react";
import { Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import type { CallLog } from "../api";
import { DataList, EmptyState, RelativeTime, TypeChip } from "../ui";
import { CallDetailSheet } from "./CallDetailSheet";
import { StatusCode } from "./StatusCode";

/** Call log: a table on desktop, cards on phones (or always cards inside a side panel). */
export function CallsList({
  calls,
  loading,
  layout = "auto",
  highlight,
}: {
  calls: CallLog[] | undefined;
  loading?: boolean;
  layout?: "auto" | "cards";
  /** Ids of calls to flash briefly. */
  highlight?: Set<number>;
}) {
  const { t } = useTranslation();
  const [selected, setSelected] = useState<CallLog | null>(null);
  return (
    <>
      <DataList
        onRowClick={setSelected}
        label={t("calls.title")}
        rows={calls}
        loading={loading}
        layout={layout}
        rowKey={(c) => c.id}
        highlight={highlight ? (c) => highlight.has(c.id) : undefined}
        columns={[
          { key: "when", header: t("calls.columns.when"), render: (c) => <RelativeTime iso={c.created_at} /> },
          { key: "protocol", header: t("calls.columns.protocol"), render: (c) => <TypeChip type={c.protocol} /> },
          { key: "method", header: t("calls.columns.method"), render: (c) => <Typography variant="mono">{c.method}</Typography> },
          { key: "status", header: t("calls.columns.status"), render: (c) => <StatusCode code={c.status_code} /> },
          { key: "latency", header: t("calls.columns.latency"), align: "right", render: (c) => t("calls.latency", { value: c.latency_ms }) },
          {
            key: "error",
            header: t("calls.columns.error"),
            render: (c) => (
              <Typography variant="body2" color="error" sx={{ maxWidth: 280 }} noWrap title={c.error}>
                {c.error}
              </Typography>
            ),
          },
        ]}
        card={(c) => ({
          title: <Typography variant="mono" sx={{ fontWeight: 600 }}>{c.method}</Typography>,
          trailing: <StatusCode code={c.status_code} />,
          subtitle: c.error ? <Typography component="span" variant="body2" color="error">{c.error}</Typography> : undefined,
          meta: (
            <>
              <TypeChip type={c.protocol} />
              <span>{t("calls.latency", { value: c.latency_ms })}</span>
              <RelativeTime iso={c.created_at} />
            </>
          ),
        })}
        empty={<EmptyState title={t("calls.empty")} />}
      />
      <CallDetailSheet call={selected} onClose={() => setSelected(null)} />
    </>
  );
}
