import type { ReactNode } from "react";
import { TipRow, useTip } from "../Tooltip";

export interface BarItem {
  key: string;
  label: string;
  value: number;
  /** Tooltip'dagi qo'shimcha qator (masalan, "120 ta kompyuter") */
  extra?: ReactNode;
}

/**
 * Gorizontal ustunlar ro'yxati — "qaysi biri ko'proq?" savoli uchun eng aniq shakl
 * (uzun nomlar ham sig'adi). Bitta seriya: legenda kerak emas, sarlavha aytib turadi.
 * Qiymat ustun uchida yoziladi.
 */
export function BarList({ items, format, onSelect }: { items: BarItem[]; format: (v: number) => string; onSelect?: (key: string) => void }) {
  const tip = useTip();
  const max = Math.max(...items.map((i) => i.value), 1);
  return (
    <ul className="barlist">
      {items.map((it) => (
        <li
          key={it.key}
          className={onSelect ? "barlist-row clickable" : "barlist-row"}
          onClick={onSelect && (() => onSelect(it.key))}
          {...tip(
            <>
              <TipRow value={format(it.value)} label={it.label} color="var(--series-1)" />
              {it.extra && <div className="muted small">{it.extra}</div>}
            </>,
          )}
        >
          <span className="barlist-label" title={it.label}>
            {it.label}
          </span>
          <span className="barlist-track">
            <span className="barlist-bar" style={{ width: `${(it.value / max) * 100}%` }} />
            <span className="barlist-value">{format(it.value)}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}
