import type { ReactNode } from "react";
import { TipRow, useTip } from "../Tooltip";

export interface BarItem {
  key: string;
  label: string;
  value: number;
  /** Nom oldidagi belgi (masalan, ishlab chiqaruvchi logotipi) */
  icon?: ReactNode;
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
          <span className={it.icon ? "barlist-label barlist-label--icon" : "barlist-label"} title={it.label}>
            {it.icon}
            {it.icon ? <span className="barlist-name">{it.label}</span> : it.label}
          </span>
          <span className="barlist-track">
            {/* 6rem — ustun uchidagi qiymat yozuvi uchun joy; hamma ustun shu qoldiqqa nisbatan chiziladi */}
            <span className="barlist-bar" style={{ width: `calc((100% - 6rem) * ${it.value / max})` }} />
            <span className="barlist-value">{format(it.value)}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}
