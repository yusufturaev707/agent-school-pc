import { TipRow, TipTitle, useTip } from "../Tooltip";
import { ChartLegend } from "./LineChart";

export interface BarGroup {
  key: string;
  label: string;
  values: (number | null)[];
}

/**
 * Gorizontal guruhlangan ustunlar: har bir toifa (masalan, hudud) uchun bir nechta ko'rsatkich
 * yonma-yon (bir xil birlikda). Uzun nomlar sig'adi; qiymat ustun uchida.
 */
export function GroupedBars({
  groups,
  series,
  format,
  onSelect,
}: {
  groups: BarGroup[];
  series: { key: string; label: string; color: string }[];
  format: (v: number) => string;
  onSelect?: (key: string) => void;
}) {
  const tip = useTip();
  const max = Math.max(1, ...groups.flatMap((g) => g.values.map((v) => v ?? 0)));
  return (
    <div className="chart">
      {series.length > 1 && <ChartLegend items={series} />}
      <ul className="barlist">
        {groups.map((g) => (
          <li
            key={g.key}
            className={onSelect ? "barlist-row clickable" : "barlist-row"}
            onClick={onSelect && (() => onSelect(g.key))}
            {...tip(
              <>
                <TipTitle>{g.label}</TipTitle>
                {series.map((s, i) => (
                  <TipRow key={s.key} color={s.color} value={g.values[i] === null ? "—" : format(g.values[i]!)} label={s.label} />
                ))}
              </>,
            )}
          >
            <span className="barlist-label" title={g.label}>
              {g.label}
            </span>
            <span style={{ display: "flex", flexDirection: "column", gap: 2, minWidth: 0 }}>
              {series.map((s, i) => (
                <span key={s.key} className="barlist-track">
                  <span
                    className="barlist-bar"
                    style={{ width: `${((g.values[i] ?? 0) / max) * 100}%`, background: s.color, height: series.length > 1 ? 9 : 12 }}
                  />
                  <span className="barlist-value">{g.values[i] === null ? "—" : format(g.values[i]!)}</span>
                </span>
              ))}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
