import { fmtPercent } from "../../lib/format";
import { TipRow, useTip } from "../Tooltip";

export interface DonutPart {
  key: string;
  label: string;
  value: number;
  color: string;
}

/**
 * Halqa: bir butunning qismlari (ko'pi bilan ~6 qism — undan ko'pi o'qilmaydi).
 * Qismlar orasida 2px oraliq; markazda jami; yonida legenda + qiymatlar (rang yolg'iz qolmaydi).
 */
export function Donut({ parts, format, centerLabel, size = 168 }: { parts: DonutPart[]; format: (v: number) => string; centerLabel?: string; size?: number }) {
  const tip = useTip();
  const total = parts.reduce((s, p) => s + p.value, 0);
  const r = size / 2 - 4;
  const inner = r * 0.66;
  const cx = size / 2;
  let angle = -Math.PI / 2;
  const gap = parts.filter((p) => p.value > 0).length > 1 ? 0.025 : 0;

  return (
    <div className="donut-wrap">
      <svg width={size} height={size} role="img" aria-label={parts.map((p) => `${p.label}: ${format(p.value)}`).join(", ")}>
        {total === 0 && <circle cx={cx} cy={cx} r={(r + inner) / 2} fill="none" stroke="var(--track)" strokeWidth={r - inner} />}
        {parts.map((p) => {
          if (p.value <= 0) return null;
          const a0 = angle + gap / 2;
          const sweep = (p.value / total) * Math.PI * 2;
          angle += sweep;
          const a1 = angle - gap / 2;
          if (sweep >= Math.PI * 2 - 0.001) {
            return <circle key={p.key} cx={cx} cy={cx} r={(r + inner) / 2} fill="none" stroke={p.color} strokeWidth={r - inner} />;
          }
          return (
            <path
              key={p.key}
              d={arc(cx, r, inner, a0, Math.max(a0 + 0.001, a1))}
              fill={p.color}
              {...tip(<TipRow color={p.color} value={`${format(p.value)} · ${fmtPercent((p.value * 100) / total)}`} label={p.label} />)}
              style={{ outline: "none" }}
            />
          );
        })}
        <text x={cx} y={cx} dy="0.1em" textAnchor="middle" className="donut-center">
          {format(total)}
        </text>
        {centerLabel && (
          <text x={cx} y={cx + 18} textAnchor="middle" className="donut-sub">
            {centerLabel}
          </text>
        )}
      </svg>
      <ul className="donut-legend">
        {parts.map((p) => (
          <li key={p.key}>
            <span className="legend-key" style={{ background: p.color }} />
            <span title={p.label}>{p.label}</span>
            <b>
              {format(p.value)} <span className="muted small">{total ? fmtPercent((p.value * 100) / total) : ""}</span>
            </b>
          </li>
        ))}
      </ul>
    </div>
  );
}

function arc(c: number, r: number, ri: number, a0: number, a1: number): string {
  const large = a1 - a0 > Math.PI ? 1 : 0;
  const p = (rad: number, a: number) => `${(c + rad * Math.cos(a)).toFixed(2)},${(c + rad * Math.sin(a)).toFixed(2)}`;
  return `M${p(r, a0)} A${r},${r} 0 ${large} 1 ${p(r, a1)} L${p(ri, a1)} A${ri},${ri} 0 ${large} 0 ${p(ri, a0)} Z`;
}
