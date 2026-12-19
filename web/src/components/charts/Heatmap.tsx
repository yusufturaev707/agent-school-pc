import { TipRow, TipTitle, useTip } from "../Tooltip";
import { seqBins, SEQ5 } from "./palette";
import { useWidth } from "./useWidth";

/**
 * Issiqlik xaritasi: ikki kesim kesishmasi (masalan, hafta kuni × kun soati).
 * Rang — bitta tusdagi ketma-ket shkala (och — kam, to'q — ko'p). Aniq qiymat tooltip va jadvalda.
 */
export function Heatmap({
  cols,
  rows,
  value,
  format,
}: {
  cols: { key: string; label: string }[];
  rows: { key: string; label: string }[];
  value: (row: string, col: string) => number | null;
  format: (v: number) => string;
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const tip = useTip();
  const all = rows.flatMap((r) => cols.map((c) => value(r.key, c.key))).filter((v): v is number => v !== null);
  const min = Math.min(0, ...all);
  const max = Math.max(...all, 0);
  const bins = seqBins(min, max);
  const left = Math.min(160, Math.max(64, ...rows.map((r) => r.label.length * 7)));
  const cell = cols.length ? Math.max(10, Math.min(40, (width - left) / cols.length)) : 0;
  const labelEvery = Math.max(1, Math.ceil(36 / Math.max(cell, 1)));
  const h = rows.length * cell + 24;

  return (
    <div ref={ref} className="chart">
      {width > 0 && (
        <svg width={width} height={h} role="img" aria-label="Issiqlik xaritasi">
          {rows.map((r, ri) => (
            <g key={r.key}>
              <text x={left - 8} y={ri * cell + cell / 2} dy="0.32em" textAnchor="end" className="axis-text">
                {r.label.length > 22 ? `${r.label.slice(0, 21)}…` : r.label}
              </text>
              {cols.map((c, ci) => {
                const v = value(r.key, c.key);
                return (
                  <rect
                    key={c.key}
                    className="heat-cell"
                    x={left + ci * cell}
                    y={ri * cell}
                    width={cell}
                    height={cell}
                    rx={3}
                    fill={v === null ? "var(--track)" : bins.color(v)}
                    {...tip(
                      <>
                        <TipTitle>
                          {r.label} · {c.label}
                        </TipTitle>
                        <TipRow value={v === null ? "Ma'lumot yo'q" : format(v)} label="" />
                      </>,
                    )}
                  />
                );
              })}
            </g>
          ))}
          {cols.map((c, ci) =>
            ci % labelEvery === 0 ? (
              <text key={c.key} x={left + ci * cell + cell / 2} y={rows.length * cell + 16} textAnchor="middle" className="axis-text">
                {c.label}
              </text>
            ) : null,
          )}
        </svg>
      )}
      <SeqLegend min={min} max={max} format={format} />
    </div>
  );
}

export function SeqLegend({ min, max, format }: { min: number; max: number; format: (v: number) => string }) {
  return (
    <div className="seq-legend">
      <span>{format(min)}</span>
      <span className="seq-legend__ramp">
        {SEQ5.map((c) => (
          <i key={c} style={{ background: c }} />
        ))}
      </span>
      <span>{format(max)}</span>
    </div>
  );
}
