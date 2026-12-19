import { RANGE_PRESETS, type RangeKey } from "../lib/range";

/** Sana oralig'i filtri — sahifadagi hamma grafik va raqamlarga birdek ta'sir qiladi. */
export function RangePicker({ value, onChange, allowed }: { value: RangeKey; onChange: (k: RangeKey) => void; allowed?: RangeKey[] }) {
  const presets = allowed ? RANGE_PRESETS.filter((p) => allowed.includes(p.key)) : RANGE_PRESETS;
  return (
    <label className="filter">
      <span className="muted small">Davr</span>
      <select value={value} onChange={(e) => onChange(e.target.value as RangeKey)}>
        {presets.map((p) => (
          <option key={p.key} value={p.key}>
            {p.label}
          </option>
        ))}
      </select>
    </label>
  );
}
