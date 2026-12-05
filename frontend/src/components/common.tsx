import { useState, type ReactNode } from "react";

/** Mostra um segredo uma única vez, com botão de copiar. */
export function SecretBox({ label, value, onClose }: { label: string; value: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="secret card">
      <strong>{label}</strong>
      <p className="muted">Copie agora: este valor não aparece de novo.</p>
      <code>{value}</code>
      <div className="row">
        <button
          onClick={async () => {
            await navigator.clipboard.writeText(value);
            setCopied(true);
          }}
        >
          {copied ? "Copiado" : "Copiar"}
        </button>
        <button onClick={onClose}>Fechar</button>
      </div>
    </div>
  );
}

export function StatusBadge({ status }: { status: string }) {
  const label: Record<string, string> = {
    pending: "pendente",
    active: "ativo",
    unhealthy: "fora do ar",
    disabled: "desativado",
    inactive: "inativa",
  };
  return <span className={`status status-${status}`}>{label[status] ?? status}</span>;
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
  if (!error) return null;
  return <p className="error">{(error as Error).message}</p>;
}
