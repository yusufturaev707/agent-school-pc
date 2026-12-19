import { fmtCompact, niceTicks } from "../../lib/format";
import { TipRow, TipTitle, useTip } from "../Tooltip";
import { ChartLegend, type XPoint } from "./LineChart";
import { useWidth } from "./useWidth";

export interface ColumnSeries {
  key: string;
  label: string;
  color: string;
  values: (number | null)[];
}

const M = { top: 20, right: 8, bottom: 26, left: 48 };
const MAX_BAR = 28;
const LABEL_SPACE = 48;

/**
 * Vertikal ustunlar. Bitta seriya — oddiy ustun; bir nechta — qatlamli (stacked):
 * bir butunning qismlari (masalan, kunlar bo'yicha hudud ulushi). Qatlamlar orasida 2px "sirt" oralig'i.
 */
export function Columns({ x, series, format, height = 260, yLabel }: { x: XPoint[]; series: ColumnSeries[]; format: (v: number) => string; height?: number; yLabel?: string }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const tip = useTip();
  const innerW = Math.max(0, width - M.left - M.right);
  const innerH = height - M.top - M.bottom;
  const totals = x.map((_, i) => series.reduce((s, sr) => s + (sr.values[i] ?? 0), 0));
  const ticks = niceTicks(Math.max(0, ...totals));
  const yMax = ticks[ticks.length - 1] || 1;
  const y = (v: number) => M.top + innerH - (v / yMax) * innerH;
  const band = x.length ? innerW / x.length : 0;
  const barW = Math.max(2, Math.min(MAX_BAR, band - 4));
  const labelEvery = Math.max(1, Math.ceil(LABEL_SPACE / Math.max(band, 1)));
  const peak = totals.reduce((best, v, i) => (v > (totals[best] ?? -1) ? i : best), 0);

  return (
    <div ref={ref} className="chart">
      {series.length > 1 && <ChartLegend items={series} />}
      {width > 0 && (
        <svg width={width} height={height} role="img" aria-label={`Ustunli grafik: ${series.map((s) => s.label).join(", ")}`}>
          {ticks.map((t) => (
            <g key={t}>
              <line x1={M.left} x2={width - M.right} y1={y(t)} y2={y(t)} className={t === 0 ? "axis-base" : "grid"} />
              <text x={M.left - 8} y={y(t)} dy="0.32em" textAnchor="end" className="axis-text">
                {fmtCompact(t)}
              </text>
            </g>
          ))}
          {yLabel && (
            <text x={M.left - 8} y={8} textAnchor="end" className="axis-text">
              {yLabel}
            </text>
          )}
          {x.map((p, i) => {
            const bx = M.left + i * band + (band - barW) / 2;
            let acc = 0;
            const segs = series
              .map((s) => {
                const v = s.values[i] ?? 0;
                const seg = { key: s.key, color: s.color, from: acc, to: acc + v };
                acc += v;
                return seg;
              })
              .filter((sg) => sg.to > sg.from);
            return (
              <g
                key={p.key}
                className="col"
                {...tip(
                  <>
                    <TipTitle>{p.title}</TipTitle>
                    {series.map((s) => (
                      <TipRow key={s.key} color={s.color} value={s.values[i] === null ? "—" : format(s.values[i] ?? 0)} label={s.label} />
                    ))}
                    {series.length > 1 && <TipRow value={format(totals[i])} label="Jami" />}
                  </>,
                )}
              >
                <rect x={M.left + i * band} y={M.top} width={band} height={innerH} fill="transparent" />
                {segs.map((sg, j) => {
                  const top = y(sg.to);
                  const bottom = y(sg.from) - (j > 0 ? 2 : 0); // qatlamlar orasida 2px oraliq
                  const h = Math.max(0, bottom - top);
                  const isTop = j === segs.length - 1;
                  return isTop ? (
                    <path key={sg.key} d={roundTop(bx, top, barW, h)} fill={sg.color} />
                  ) : (
                    <rect key={sg.key} x={bx} y={top} width={barW} height={h} fill={sg.color} />
                  );
                })}
                {i === peak && totals[i] > 0 && (
                  <text x={bx + barW / 2} y={y(totals[i]) - 6} textAnchor="middle" className="value-text">
                    {format(totals[i])}
                  </text>
                )}
                {i % labelEvery === 0 && (
                  <text x={M.left + i * band + band / 2} y={height - 6} textAnchor="middle" className="axis-text">
                    {p.label}
                  </text>
                )}
              </g>
            );
          })}
        </svg>
      )}
    </div>
  );
}

/** Tepasi 4px yumaloq, asosi to'g'ri burchakli. */
function roundTop(x: number, y: number, w: number, h: number): string {
  const r = Math.min(4, w / 2, h);
  return `M${x},${y + h} V${y + r} Q${x},${y} ${x + r},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h} Z`;
}
