import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { Box, Paper, Stack, Typography, useColorScheme } from "@mui/material";
import { fmtBucketTime, fmtTick, niceTicks } from "./format";

/** Categorical slots (validated light/dark steps) and the reserved "critical" status red. */
const PALETTE = {
  light: { s1: "#257de0", s2: "#f47230", s3: "#00b894", critical: "#dc3c3d" },
  dark: { s1: "#338ced", s2: "#e76624", s3: "#00a888", critical: "#dc3c3d" },
};
export type SeriesColor = keyof (typeof PALETTE)["light"];

export function useSeriesColor() {
  const { colorScheme } = useColorScheme();
  const p = PALETTE[colorScheme === "dark" ? "dark" : "light"];
  return (c: SeriesColor) => p[c];
}

export interface Series {
  key: string;
  label: string;
  color: SeriesColor;
  /** One value per point; null leaves a gap (lines) or nothing (bars). */
  values: (number | null)[];
}

const M = { top: 8, right: 8, bottom: 22, left: 48 };

function useWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setWidth(Math.floor(e.contentRect.width)));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, width] as const;
}

/**
 * Time series over fixed buckets: stacked bars ("bars") or lines ("lines").
 * A crosshair snaps to the nearest bucket and one tooltip lists every series;
 * arrow keys move it when the chart has focus. A hidden table carries the same
 * numbers for screen readers.
 */
export function TimeSeriesChart({
  times,
  bucketSeconds,
  series,
  kind,
  format,
  label,
  height = 180,
  extra,
}: {
  times: string[];
  bucketSeconds: number;
  series: Series[];
  kind: "bars" | "lines";
  format: (v: number) => string;
  label: string;
  height?: number;
  /** Extra tooltip rows for a bucket (for example calls per second). */
  extra?: (i: number) => { label: string; value: string }[];
}) {
  const [ref, width] = useWidth();
  const color = useSeriesColor();
  const [hover, setHover] = useState<number | null>(null);
  const n = times.length;
  const plotW = Math.max(0, width - M.left - M.right);
  const plotH = height - M.top - M.bottom;
  const band = n ? plotW / n : 0;

  const max = useMemo(() => {
    if (kind === "bars") {
      let m = 0;
      for (let i = 0; i < n; i++)
        m = Math.max(
          m,
          series.reduce((s, se) => s + (se.values[i] ?? 0), 0),
        );
      return m;
    }
    return Math.max(0, ...series.flatMap((s) => s.values.map((v) => v ?? 0)));
  }, [series, n, kind]);
  const ticks = niceTicks(max);
  const top = ticks[ticks.length - 1] || 1;
  const y = (v: number) => M.top + plotH - (v / top) * plotH;

  // About one x label per 70px.
  const every = Math.max(1, Math.ceil(n / Math.max(1, Math.floor(plotW / 70))));

  const onMove = (e: PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    const i = Math.floor((e.clientX - box.left) / band);
    setHover(Math.min(n - 1, Math.max(0, i)));
  };
  const onKey = (e: KeyboardEvent) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    setHover((h) => Math.min(n - 1, Math.max(0, (h ?? n - 1) + (e.key === "ArrowRight" ? 1 : -1))));
  };

  const tipLeft = hover !== null ? M.left + band * (hover + 0.5) : 0;

  return (
    <Box>
      {series.length > 1 && (
        <Stack direction="row" spacing={2} sx={{ mb: 1, flexWrap: "wrap", rowGap: 0.5 }} aria-hidden>
          {series.map((s) => (
            <Stack key={s.key} direction="row" spacing={0.75} sx={{ alignItems: "center" }}>
              <Box
                sx={
                  kind === "bars"
                    ? { width: 10, height: 10, borderRadius: "2px", bgcolor: color(s.color) }
                    : { width: 14, height: 2, borderRadius: 1, bgcolor: color(s.color) }
                }
              />
              <Typography variant="caption" color="text.secondary">
                {s.label}
              </Typography>
            </Stack>
          ))}
        </Stack>
      )}
      <Box ref={ref} sx={{ position: "relative", width: "100%", height }}>
        {width > 0 && (
          <svg
            width={width}
            height={height}
            role="img"
            aria-label={label}
            tabIndex={0}
            onKeyDown={onKey}
            onBlur={() => setHover(null)}
            style={{ display: "block", outline: "none" }}
          >
            {ticks.map((tv) => (
              <g key={tv}>
                <Box
                  component="line"
                  x1={M.left}
                  x2={M.left + plotW}
                  y1={y(tv)}
                  y2={y(tv)}
                  sx={{ stroke: (t) => (tv === 0 ? t.vars?.palette.text.disabled : t.vars?.palette.divider), strokeWidth: 1 }}
                />
                <Box
                  component="text"
                  x={M.left - 6}
                  y={y(tv)}
                  dy="0.32em"
                  textAnchor="end"
                  sx={{ fill: (t) => t.vars?.palette.text.secondary, fontSize: 11, fontVariantNumeric: "tabular-nums" }}
                >
                  {format(tv)}
                </Box>
              </g>
            ))}
            {times.map((t, i) =>
              i % every === 0 ? (
                <Box
                  component="text"
                  key={t}
                  x={M.left + band * (i + 0.5)}
                  y={height - 6}
                  textAnchor="middle"
                  sx={{ fill: (th) => th.vars?.palette.text.secondary, fontSize: 11 }}
                >
                  {fmtTick(t, bucketSeconds)}
                </Box>
              ) : null,
            )}

            {kind === "bars" &&
              times.map((t, i) => {
                const w = Math.max(1, band - 2);
                const x = M.left + band * i + (band - w) / 2;
                let acc = 0;
                const segs = series.map((s) => ({ s, v: s.values[i] ?? 0 })).filter((d) => d.v > 0);
                return (
                  <g key={t} opacity={hover === null || hover === i ? 1 : 0.55}>
                    {segs.map(({ s, v }, j) => {
                      const y0 = y(acc);
                      acc += v;
                      const y1 = y(acc);
                      // 2px surface gap between stacked segments.
                      const h = Math.max(1, y0 - y1 - (j > 0 ? 2 : 0));
                      const r = j === segs.length - 1 ? Math.min(2, w / 2, h) : 0;
                      return <path key={s.key} fill={color(s.color)} d={roundedTop(x, y0 - (j > 0 ? 2 : 0) - h, w, h, r)} />;
                    })}
                  </g>
                );
              })}

            {kind === "lines" &&
              series.map((s) => (
                <path
                  key={s.key}
                  d={linePath(s.values, (i) => M.left + band * (i + 0.5), y)}
                  fill="none"
                  stroke={color(s.color)}
                  strokeWidth={2}
                  strokeLinejoin="round"
                  strokeLinecap="round"
                />
              ))}

            {hover !== null && (
              <Box
                component="line"
                x1={tipLeft}
                x2={tipLeft}
                y1={M.top}
                y2={M.top + plotH}
                sx={{ stroke: (t) => t.vars?.palette.text.secondary, strokeWidth: 1, strokeDasharray: "3 3" }}
              />
            )}
            {kind === "lines" &&
              hover !== null &&
              series.map((s) =>
                s.values[hover] != null ? (
                  <Box
                    component="circle"
                    key={s.key}
                    cx={tipLeft}
                    cy={y(s.values[hover]!)}
                    r={4}
                    fill={color(s.color)}
                    sx={{ stroke: (t) => t.vars?.palette.background.paper, strokeWidth: 2 }}
                  />
                ) : null,
              )}
            <rect
              x={M.left}
              y={M.top}
              width={plotW}
              height={plotH}
              fill="transparent"
              onPointerMove={onMove}
              onPointerDown={onMove}
              onPointerLeave={() => setHover(null)}
            />
          </svg>
        )}
        {hover !== null && width > 0 && (
          <Paper
            elevation={4}
            sx={{
              position: "absolute",
              top: 0,
              left: tipLeft,
              transform: tipLeft > width / 2 ? "translateX(calc(-100% - 12px))" : "translateX(12px)",
              px: 1.25,
              py: 0.75,
              pointerEvents: "none",
              minWidth: 140,
              zIndex: 1,
            }}
          >
            <Typography variant="caption" color="text.secondary" component="div">
              {fmtBucketTime(times[hover])}
            </Typography>
            {series.map((s) => (
              <Stack key={s.key} direction="row" spacing={1} sx={{ alignItems: "center" }}>
                <Box sx={{ width: 12, height: 2, borderRadius: 1, bgcolor: color(s.color), flexShrink: 0 }} />
                <Typography variant="body2" sx={{ fontWeight: 700, fontVariantNumeric: "tabular-nums" }}>
                  {s.values[hover] == null ? "-" : format(s.values[hover]!)}
                </Typography>
                <Typography variant="caption" color="text.secondary">
                  {s.label}
                </Typography>
              </Stack>
            ))}
            {extra?.(hover).map((r) => (
              <Stack key={r.label} direction="row" spacing={1} sx={{ alignItems: "center", pl: 2.5 }}>
                <Typography variant="body2" sx={{ fontWeight: 700, fontVariantNumeric: "tabular-nums" }}>
                  {r.value}
                </Typography>
                <Typography variant="caption" color="text.secondary">
                  {r.label}
                </Typography>
              </Stack>
            ))}
          </Paper>
        )}
      </Box>
      <Box component="table" sx={visuallyHidden}>
        <caption>{label}</caption>
        <thead>
          <tr>
            <th scope="col">-</th>
            {series.map((s) => (
              <th key={s.key} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {times.map((t, i) => (
            <tr key={t}>
              <th scope="row">{fmtBucketTime(t)}</th>
              {series.map((s) => (
                <td key={s.key}>{s.values[i] == null ? "-" : format(s.values[i]!)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </Box>
    </Box>
  );
}

const visuallyHidden = {
  position: "absolute",
  width: 1,
  height: 1,
  overflow: "hidden",
  clip: "rect(0 0 0 0)",
  whiteSpace: "nowrap",
} as const;

function roundedTop(x: number, yTop: number, w: number, h: number, r: number): string {
  if (r <= 0) return `M${x},${yTop}h${w}v${h}h${-w}Z`;
  return `M${x},${yTop + h}V${yTop + r}Q${x},${yTop} ${x + r},${yTop}H${x + w - r}Q${x + w},${yTop} ${x + w},${yTop + r}V${yTop + h}Z`;
}

export function linePath(values: (number | null)[], x: (i: number) => number, y: (v: number) => number): string {
  let d = "";
  let pen = false;
  values.forEach((v, i) => {
    if (v == null) {
      pen = false;
      return;
    }
    d += `${pen ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`;
    pen = true;
  });
  return d;
}

/** Bars for the last minute of live traffic: one per second, newest on the right. */
export function LiveSparkline({ values, label, height = 36 }: { values: number[]; label: string; height?: number }) {
  const [ref, width] = useWidth();
  const color = useSeriesColor();
  const max = Math.max(1, ...values);
  const band = values.length ? width / values.length : 0;
  return (
    <Box ref={ref} sx={{ width: "100%", height }}>
      {width > 0 && (
        <svg width={width} height={height} role="img" aria-label={label} style={{ display: "block" }}>
          {values.map((v, i) => {
            const h = v ? Math.max(2, (v / max) * (height - 2)) : 1;
            return (
              <rect
                key={i}
                x={band * i + 0.5}
                y={height - h}
                width={Math.max(1, band - 1)}
                height={h}
                rx={Math.min(1.5, band / 3)}
                fill={v ? color("s1") : "currentColor"}
                opacity={v ? 1 : 0.15}
              />
            );
          })}
        </svg>
      )}
    </Box>
  );
}
