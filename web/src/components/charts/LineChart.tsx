import { useState, type PointerEvent } from "react";
import { fmtCompact, niceTicks } from "../../lib/format";
import { TipRow, TipTitle, useTip } from "../Tooltip";
import { useWidth } from "./useWidth";

export interface XPoint {
  key: string;
  /** O'qdagi qisqa yozuv */
  label: string;
  /** Tooltip sarlavhasi */
  title: string;
}

export interface LineSeries {
  key: string;
  label: string;
  color: string;
  values: (number | null)[];
  dashed?: boolean;
}

const M = { top: 16, right: 16, bottom: 26, left: 48 };
const LABEL_SPACE = 52;

/**
 * Vaqt bo'yicha o'zgarish (bir nechta seriya bo'lishi mumkin, lekin BITTA Y o'qi).
 * Kursor bilan yurilganda vertikal chiziq va hamma seriyaning qiymati tooltip'da.
 * 4 tagacha seriya bo'lsa — nomlari chiziq uchida yoziladi.
 */
export function LineChart({
  x,
  series,
  format,
  height = 260,
  area = false,
  yLabel,
}: {
  x: XPoint[];
  series: LineSeries[];
  format: (v: number) => string;
  height?: number;
  area?: boolean;
  yLabel?: string;
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const tip = useTip();
  const [hover, setHover] = useState<number | null>(null);

  const direct = series.length > 1 && series.length <= 4;
  const right = direct ? 96 : M.right;
  const innerW = Math.max(0, width - M.left - right);
  const innerH = height - M.top - M.bottom;
  const max = Math.max(0, ...series.flatMap((s) => s.values.map((v) => v ?? 0)));
  const ticks = niceTicks(max);
  const yMax = ticks[ticks.length - 1] || 1;
  const n = x.length;
  const xPos = (i: number) => M.left + (n <= 1 ? innerW / 2 : (i / (n - 1)) * innerW);
  const yPos = (v: number) => M.top + innerH - (v / yMax) * innerH;
  const labelEvery = Math.max(1, Math.ceil(LABEL_SPACE / Math.max(1, innerW / Math.max(1, n - 1))));

  const path = (vals: (number | null)[]) => {
    let d = "";
    let pen = false;
    vals.forEach((v, i) => {
      if (v === null) {
        pen = false;
        return;
      }
      d += `${pen ? "L" : "M"}${xPos(i).toFixed(1)},${yPos(v).toFixed(1)}`;
      pen = true;
    });
    return d;
  };

  const indexAt = (e: PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    const i = n <= 1 ? 0 : Math.round(((e.clientX - box.left) / box.width) * (n - 1));
    return Math.max(0, Math.min(n - 1, i));
  };

  // Chiziq uchidagi nomlar bir-birining ustiga tushmasin
  const ends = direct
    ? series
        .map((s) => {
          const last = [...s.values].reverse().find((v) => v !== null) ?? 0;
          return { key: s.key, label: s.label, color: s.color, y: yPos(last) };
        })
        .sort((a, b) => a.y - b.y)
        .reduce<{ key: string; label: string; color: string; y: number }[]>((acc, e) => {
          const prev = acc[acc.length - 1];
          acc.push({ ...e, y: prev && e.y - prev.y < 14 ? prev.y + 14 : e.y });
          return acc;
        }, [])
    : [];

  const tipFor = (i: number) => (
    <>
      <TipTitle>{x[i]?.title}</TipTitle>
      {series.map((sr) => (
        <TipRow key={sr.key} color={sr.color} value={sr.values[i] === null || sr.values[i] === undefined ? "—" : format(sr.values[i]!)} label={sr.label} />
      ))}
    </>
  );

  return (
    <div ref={ref} className="chart">
      {series.length > 1 && !direct && <ChartLegend items={series} />}
      {width > 0 && (
        <svg width={width} height={height} role="img" aria-label={`Chiziqli grafik: ${series.map((s) => s.label).join(", ")}`}>
          {ticks.map((t) => (
            <g key={t}>
              <line x1={M.left} x2={width - right} y1={yPos(t)} y2={yPos(t)} className={t === 0 ? "axis-base" : "grid"} />
              <text x={M.left - 8} y={yPos(t)} dy="0.32em" textAnchor="end" className="axis-text">
                {fmtCompact(t)}
              </text>
            </g>
          ))}
          {yLabel && (
            <text x={M.left - 8} y={6} textAnchor="end" className="axis-text">
              {yLabel}
            </text>
          )}
          {x.map((p, i) =>
            i % labelEvery === 0 || i === n - 1 ? (
              <text key={p.key} x={xPos(i)} y={height - 6} textAnchor={i === 0 && n > 1 ? "start" : i === n - 1 && n > 1 ? "end" : "middle"} className="axis-text">
                {i === n - 1 || i % labelEvery === 0 ? p.label : ""}
              </text>
            ) : null,
          )}
          {area &&
            series.length === 1 &&
            series.map((s) => {
              const d = path(s.values);
              if (!d) return null;
              const first = s.values.findIndex((v) => v !== null);
              const last = s.values.length - 1 - [...s.values].reverse().findIndex((v) => v !== null);
              return <path key={`a-${s.key}`} d={`${d}L${xPos(last)},${yPos(0)}L${xPos(first)},${yPos(0)}Z`} fill={s.color} opacity={0.14} />;
            })}
          {series.map((s) => (
            <path
              key={s.key}
              d={path(s.values)}
              fill="none"
              stroke={s.color}
              strokeWidth={2}
              strokeLinejoin="round"
              strokeLinecap="round"
              strokeDasharray={s.dashed ? "5 4" : undefined}
            />
          ))}
          {/* Bitta nuqtali seriyalar ko'rinsin */}
          {series.map((s) =>
            s.values.map((v, i) =>
              v !== null && (s.values[i - 1] ?? null) === null && (s.values[i + 1] ?? null) === null ? (
                <circle key={`${s.key}-${i}`} cx={xPos(i)} cy={yPos(v)} r={4} fill={s.color} stroke="var(--chart-surface)" strokeWidth={2} />
              ) : null,
            ),
          )}
          {ends.map((e) => (
            <text key={e.key} x={width - right + 8} y={e.y} dy="0.32em" className="axis-text" style={{ fill: "var(--on-surface)" }}>
              <tspan fill={e.color}>●</tspan> {e.label.length > 12 ? `${e.label.slice(0, 11)}…` : e.label}
            </text>
          ))}
          {hover !== null && (
            <g pointerEvents="none">
              <line x1={xPos(hover)} x2={xPos(hover)} y1={M.top} y2={M.top + innerH} className="crosshair" />
              {series.map((s) =>
                s.values[hover] !== null ? (
                  <circle key={s.key} cx={xPos(hover)} cy={yPos(s.values[hover]!)} r={4.5} fill={s.color} stroke="var(--chart-surface)" strokeWidth={2} />
                ) : null,
              )}
            </g>
          )}
          <rect
            x={M.left - 8}
            y={M.top}
            width={innerW + 16}
            height={innerH}
            fill="transparent"
            tabIndex={0}
            onPointerMove={(e) => {
              const i = indexAt(e);
              setHover(i);
              tip(tipFor(i)).onPointerMove(e);
            }}
            onPointerLeave={() => {
              setHover(null);
              tip(null).onPointerLeave();
            }}
            onFocus={(e) => {
              setHover(n - 1);
              tip(tipFor(n - 1)).onFocus(e);
            }}
            onBlur={() => {
              setHover(null);
              tip(null).onBlur();
            }}
          />
        </svg>
      )}
    </div>
  );
}

/** Legenda: rangli belgi + nom (matn doim matn rangida). */
export function ChartLegend({ items }: { items: { key: string; label: string; color: string; dashed?: boolean }[] }) {
  return (
    <ul className="legend">
      {items.map((it) => (
        <li key={it.key}>
          <span className="legend-key" style={{ background: it.color, height: it.dashed ? 3 : 12, borderRadius: it.dashed ? 2 : 4 }} />
          {it.label}
        </li>
      ))}
    </ul>
  );
}
