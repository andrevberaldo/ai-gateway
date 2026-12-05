import i18n from "i18next";

const nf = (o: Intl.NumberFormatOptions) => new Intl.NumberFormat(i18n.language || "en", o);

/** 1234 -> "1,234"; large numbers compact: "12.3K". */
export function fmtCount(n: number): string {
  return n >= 100_000 ? nf({ notation: "compact", maximumFractionDigits: 1 }).format(n) : nf({}).format(n);
}

/** Calls per second with sensible precision: 0.004 -> "<0.01", 0.25 -> "0.25", 12.3 -> "12.3". */
export function fmtRate(n: number): string {
  if (n === 0) return "0";
  if (n < 0.01) return `<${nf({ maximumFractionDigits: 2 }).format(0.01)}`;
  return nf({ maximumFractionDigits: n < 10 ? 2 : 1 }).format(n);
}

export function fmtPercent(v: number): string {
  return nf({ style: "percent", maximumFractionDigits: v > 0 && v < 0.01 ? 2 : 1 }).format(v);
}

/** Milliseconds, switching to seconds from 1 s. */
export function fmtMs(ms: number): string {
  if (ms >= 1000) return `${nf({ maximumFractionDigits: 2 }).format(ms / 1000)} s`;
  return `${nf({ maximumFractionDigits: ms < 10 ? 1 : 0 }).format(ms)} ms`;
}

export function fmtBytes(b: number): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (b >= 1024 && i < units.length - 1) {
    b /= 1024;
    i++;
  }
  return `${nf({ maximumFractionDigits: i ? 1 : 0 }).format(b)} ${units[i]}`;
}

/** Relative change from prev to cur, or null when there is nothing to compare. */
export function delta(cur: number, prev: number): number | null {
  if (!prev) return null;
  return (cur - prev) / prev;
}

/** Axis label for a bucket start, depending on the bucket size. */
export function fmtTick(iso: string, bucketSeconds: number): string {
  const d = new Date(iso);
  if (bucketSeconds >= 6 * 3600)
    return new Intl.DateTimeFormat(i18n.language || "en", { day: "2-digit", month: "2-digit" }).format(d);
  if (bucketSeconds >= 3600)
    return new Intl.DateTimeFormat(i18n.language || "en", { day: "2-digit", month: "2-digit", hour: "2-digit" }).format(d);
  return new Intl.DateTimeFormat(i18n.language || "en", { hour: "2-digit", minute: "2-digit" }).format(d);
}

export function fmtBucketTime(iso: string): string {
  return new Intl.DateTimeFormat(i18n.language || "en", { dateStyle: "short", timeStyle: "short" }).format(new Date(iso));
}

/** "Nice" upper bound and ticks for a y axis starting at 0. */
export function niceTicks(max: number, count = 4): number[] {
  if (max <= 0) return [0, 1];
  const raw = max / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw;
  const ticks: number[] = [];
  for (let v = 0; v <= max + step * 0.0001; v += step) ticks.push(+v.toPrecision(12));
  if (ticks[ticks.length - 1] < max) ticks.push(+(ticks[ticks.length - 1] + step).toPrecision(12));
  return ticks;
}
