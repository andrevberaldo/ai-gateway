import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../i18n/format";

/** Shows a secret only once, with a copy button. */
export function SecretBox({ label, value, onClose }: { label: string; value: string; onClose: () => void }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="secret card">
      <strong>{label}</strong>
      <p className="muted">{t("common.copyNow")}</p>
      <code>{value}</code>
      <div className="row">
        <button
          onClick={async () => {
            await navigator.clipboard.writeText(value);
            setCopied(true);
          }}
        >
          {copied ? t("common.copied") : t("common.copy")}
        </button>
        <button onClick={onClose}>{t("common.close")}</button>
      </div>
    </div>
  );
}

const STATUSES = ["pending", "active", "unhealthy", "disabled", "inactive"] as const;
type KnownStatus = (typeof STATUSES)[number];
const isKnownStatus = (s: string): s is KnownStatus => (STATUSES as readonly string[]).includes(s);

export function StatusBadge({ status }: { status: string }) {
  const { t } = useTranslation();
  return <span className={`status status-${status}`}>{isKnownStatus(status) ? t(`status.${status}`) : status}</span>;
}

export function Section({ title, children, actions }: { title: string; children: ReactNode; actions?: ReactNode }) {
  return (
    <section className="card">
      <div className="row">
        <h2>{title}</h2>
        {actions}
      </div>
      {children}
    </section>
  );
}

export function ErrorText({ error }: { error: unknown }) {
  // Subscribe to language changes so the message re-renders translated.
  useTranslation();
  if (!error) return null;
  return <p className="error">{errorMessage(error)}</p>;
}
