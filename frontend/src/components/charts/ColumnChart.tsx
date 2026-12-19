import { fmtNumber, niceTicks } from "../../lib/format";
import { TipRow, useTip } from "../Tooltip";
import { useWidth } from "./useWidth";

export interface Column {
  key: string;
  /** X o'qidagi qisqa yozuv (masalan, "14" yoki "Mar") */
  label: string;
  /** Tooltip sarlavhasi (masalan, "14.03.2026, 10:00") */
  title: string;
  value: number;
}

const HEIGHT = 220;
const M = { top: 20, right: 8, bottom: 24, left: 40 };
const MAX_BAR = 24; // ustun hech qachon 24px dan qalin emas — qolgani "havo"
const LABEL_SPACE = 44; // bitta X yozuvi uchun kerakli joy (px)

/**
 * Vaqt bo'yicha ustunli grafik (soat/kun/oy). Bitta seriya, bitta Y o'qi.
 * Faqat eng katta qiymat yoziladi — qolganlari o'q, tooltip va jadvalda.
 */
export function ColumnChart({ data, format, unit }: { data: Column[]; format: (v: number) => string; unit: string }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const tip = useTip();

  const innerW = Math.max(0, width - M.left - M.right);
  const innerH = HEIGHT - M.top - M.bottom;
  const maxValue = Math.max(...data.map((d) => d.value), 0);
  const ticks = niceTicks(maxValue);
  const yMax = ticks[ticks.length - 1];
  const y = (v: number) => M.top + innerH - (v / yMax) * innerH;

  const band = data.length ? innerW / data.length : 0;
  const barW = Math.max(2, Math.min(MAX_BAR, band - 2)); // qo'shni ustunlar orasida kamida 2px
  const labelEvery = Math.max(1, Math.ceil(LABEL_SPACE / Math.max(band, 1)));
  const peak = data.reduce((best, d, i) => (d.value > (data[best]?.value ?? -1) ? i : best), 0);

  return (
    <div ref={ref} className="chart">
      {width > 0 && (
        <svg width={width} height={HEIGHT} role="img" aria-label={`Ustunli grafik, ${unit}`}>
          {/* Gorizontal yordamchi chiziqlar va Y o'qi yozuvlari */}
          {ticks.map((t) => (
            <g key={t}>
              <line x1={M.left} x2={width - M.right} y1={y(t)} y2={y(t)} className={t === 0 ? "axis-base" : "grid"} />
              <text x={M.left - 6} y={y(t)} dy="0.32em" textAnchor="end" className="axis-text">
                {fmtNumber(t)}
              </text>
            </g>
          ))}
          <text x={M.left - 6} y={8} textAnchor="end" className="axis-text">
            {unit}
          </text>

          {data.map((d, i) => {
            const x = M.left + i * band + (band - barW) / 2;
            const top = y(d.value);
            return (
              <g key={d.key} className="col" {...tip(<TipRow value={format(d.value)} label={d.title} color="var(--series-1)" />)}>
                {/* Ko'rinmas katta "nishon" — kursor ingichka ustunga aniq tushishi shart emas */}
                <rect x={M.left + i * band} y={M.top} width={band} height={innerH} fill="transparent" />
                {d.value > 0 && <path d={columnPath(x, top, barW, M.top + innerH - top)} className="col-bar" />}
                {i === peak && d.value > 0 && (
                  <text x={x + barW / 2} y={top - 6} textAnchor="middle" className="value-text">
                    {format(d.value)}
                  </text>
                )}
                {i % labelEvery === 0 && (
                  <text x={M.left + i * band + band / 2} y={HEIGHT - 6} textAnchor="middle" className="axis-text">
                    {d.label}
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

/** Tepasi 4px yumaloq, pasti (asos chizig'ida) to'g'ri burchakli ustun. */
function columnPath(x: number, y: number, w: number, h: number): string {
  const r = Math.min(4, w / 2, h);
  return `M${x},${y + h} V${y + r} Q${x},${y} ${x + r},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h} Z`;
}
