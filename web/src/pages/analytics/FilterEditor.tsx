import { useEffect, useMemo, useState } from "react";
import { fetchValues, type CatalogDimension, type DimValue } from "../../api/analytics";
import { Ic } from "../../components/Icon";
import { fmtNumber } from "../../lib/format";

/**
 * Filtr qo'shish: kesimni tanlang -> qiymatlar ro'yxati (serverdan, eng ko'p uchraydiganlari birinchi)
 * -> belgilang. Masalan: "Hudud = Andijon, Namangan" yoki "Dastur = chrome.exe".
 */
export function FilterEditor({
  dims,
  value,
  onChange,
}: {
  dims: CatalogDimension[];
  value: Record<string, string[]>;
  onChange: (filters: Record<string, string[]>) => void;
}) {
  const [editing, setEditing] = useState<string | null>(null);
  const [labels, setLabels] = useState<Record<string, Record<string, string>>>({});
  const filterable = dims.filter((d) => !d.time);

  const remember = (dim: string, items: DimValue[]) =>
    setLabels((l) => ({ ...l, [dim]: { ...(l[dim] ?? {}), ...Object.fromEntries(items.map((i) => [i.key, i.label])) } }));

  return (
    <div className="stack" style={{ gap: 8 }}>
      {Object.entries(value).map(([dim, keys]) => {
        const d = dims.find((x) => x.id === dim);
        if (!d || keys.length === 0) return null;
        const names = keys.map((k) => labels[dim]?.[k] ?? k);
        return (
          <div key={dim} className="row" style={{ gap: 4 }}>
            <button className="input-chip" style={{ flex: 1, minWidth: 0 }} onClick={() => setEditing(dim)} title="O'zgartirish">
              <b>{d.label}:</b> <span>{names.length > 2 ? `${names.slice(0, 2).join(", ")} +${names.length - 2}` : names.join(", ")}</span>
            </button>
            <button
              className="icon-btn"
              style={{ width: 32, height: 32 }}
              onClick={() => {
                const next = { ...value };
                delete next[dim];
                onChange(next);
              }}
              aria-label={`${d.label} filtrini olib tashlash`}
            >
              <Ic name="close" size="xs" />
            </button>
          </div>
        );
      })}
      {editing ? (
        <ValuePicker
          dim={filterable.find((d) => d.id === editing)!}
          selected={value[editing] ?? []}
          onLoaded={(items) => remember(editing, items)}
          onApply={(keys) => {
            onChange({ ...value, [editing]: keys });
            setEditing(null);
          }}
          onCancel={() => setEditing(null)}
        />
      ) : (
        <select value="" onChange={(e) => e.target.value && setEditing(e.target.value)} aria-label="Filtr qo'shish">
          <option value="">+ Filtr qo'shish…</option>
          {groupBy(filterable.filter((d) => !value[d.id]?.length)).map(([group, items]) => (
            <optgroup key={group} label={group}>
              {items.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.label}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      )}
    </div>
  );
}

function ValuePicker({
  dim,
  selected,
  onApply,
  onCancel,
  onLoaded,
}: {
  dim: CatalogDimension;
  selected: string[];
  onApply: (keys: string[]) => void;
  onCancel: () => void;
  onLoaded: (items: DimValue[]) => void;
}) {
  const [items, setItems] = useState<DimValue[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [picked, setPicked] = useState(new Set(selected));
  const [term, setTerm] = useState("");

  useEffect(() => {
    let alive = true;
    fetchValues(dim.id)
      .then((v) => {
        if (!alive) return;
        setItems(v);
        onLoaded(v);
      })
      .catch((e: Error) => alive && setError(e.message));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dim.id]);

  const shown = useMemo(() => (items ?? []).filter((i) => !term || i.label.toLowerCase().includes(term.toLowerCase())), [items, term]);
  const toggle = (k: string) =>
    setPicked((p) => {
      const n = new Set(p);
      if (n.has(k)) n.delete(k);
      else n.add(k);
      return n;
    });

  return (
    <div className="card card--tonal" style={{ padding: 12, borderRadius: 16 }}>
      <div className="row-between" style={{ marginBottom: 8 }}>
        <b>{dim.label}</b>
        <span className="muted small">{picked.size ? `${fmtNumber(picked.size)} ta tanlandi` : "hech biri"}</span>
      </div>
      <input type="search" value={term} onChange={(e) => setTerm(e.target.value)} placeholder="Qidirish…" aria-label="Qiymat qidirish" style={{ width: "100%", minHeight: 36, marginBottom: 6 }} autoFocus />
      {error && <p className="error small">{error}</p>}
      {!items && !error && <p className="muted small">Yuklanmoqda…</p>}
      <div className="value-pick">
        {shown.map((i) => (
          <label key={i.key} className="check">
            <input type="checkbox" checked={picked.has(i.key)} onChange={() => toggle(i.key)} />
            <span title={i.label}>{i.label}</span>
          </label>
        ))}
        {items && shown.length === 0 && <p className="muted small">Topilmadi</p>}
      </div>
      <div className="row" style={{ justifyContent: "flex-end", marginTop: 8, gap: 6 }}>
        <button className="text-btn" onClick={onCancel}>
          Bekor qilish
        </button>
        <button className="btn btn-sm" onClick={() => onApply([...picked])} disabled={picked.size === 0 && selected.length === 0}>
          Qo'llash
        </button>
      </div>
    </div>
  );
}

export function groupBy<T extends { group: string }>(items: T[]): [string, T[]][] {
  const m = new Map<string, T[]>();
  items.forEach((i) => m.set(i.group, [...(m.get(i.group) ?? []), i]));
  return [...m.entries()];
}
