import { fmtNumber, fmtPercent } from "../../lib/format";
import { TipRow, useTip } from "../Tooltip";

export interface SplitPart {
  key: string;
  label: string;
  value: number;
  color: string;
}

/**
 * Ingichka (8px) bo'lingan chiziq: bir butunning qismlari (masalan, 120 kompyuterdan
 * 80 tasi onlayn, 10 tasi aloqasiz, 30 tasi o'chiq). Ichida matn yo'q — nomlar
 * legendada, aniq qiymatlar tooltip va jadvalda.
 */
export function SplitBar({ parts }: { parts: SplitPart[] }) {
  const tip = useTip();
  const total = parts.reduce((s, p) => s + p.value, 0);
  if (total === 0) return <div className="split split-empty" />;
  return (
    <div className="split" role="img" aria-label={parts.map((p) => `${p.label}: ${p.value}`).join(", ")}>
      {parts
        .filter((p) => p.value > 0)
        .map((p) => (
          <span
            key={p.key}
            className="split-part"
            style={{ flexGrow: p.value, background: p.color }}
            {...tip(<TipRow value={`${fmtNumber(p.value)} (${fmtPercent((p.value * 100) / total)})`} label={p.label} color={p.color} />)}
          />
        ))}
    </div>
  );
}
