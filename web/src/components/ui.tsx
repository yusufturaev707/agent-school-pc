import { useEffect, useState, type ReactNode } from "react";
import { Ic, type IconName } from "./Icon";

export type Tone = "primary" | "success" | "warning" | "error" | "neutral";

/** KPI kartasi: ikonka, nom, katta raqam va izoh. */
export function Kpi({ icon, tone = "primary", label, value, note, loading }: { icon: IconName; tone?: Tone; label: string; value: ReactNode; note?: ReactNode; loading?: boolean }) {
  return (
    <section className={loading ? "card kpi is-loading" : "card kpi"}>
      <div className="kpi__top">
        <span className="kpi__label">{label}</span>
        <span className={`kpi__icon tone-${tone}`}>
          <Ic name={icon} size="s" />
        </span>
      </div>
      <div className="kpi__value">{value}</div>
      {note && <div className="kpi__note">{note}</div>}
    </section>
  );
}

/** Kichik raqam (stat-strip ichida). */
export function Stat({ label, value, sub, color }: { label: string; value: ReactNode; sub?: ReactNode; color?: string }) {
  return (
    <div className="stat">
      <span className="stat__k">
        {color && <i className="sw" style={{ background: color }} />}
        {label}
      </span>
      <span className="stat__v">{value}</span>
      {sub && <span className="stat__s">{sub}</span>}
    </div>
  );
}

/** Segmentli tanlov (bir nechta variantdan bittasi). */
export function Segmented<T extends string>({ value, options, onChange, small, label }: { value: T; options: { key: T; label: ReactNode; title?: string }[]; onChange: (v: T) => void; small?: boolean; label?: string }) {
  return (
    <div className={small ? "segmented segmented--s" : "segmented"} role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.key} type="button" aria-pressed={o.key === value} title={o.title} onClick={() => onChange(o.key)}>
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** O'ng tomondan chiqadigan panel (tezkor ko'rish). Esc — yopish. */
export function Sheet({ title, onClose, children, footer }: { title: ReactNode; onClose: () => void; children: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <>
      <div className="sheet-scrim" onClick={onClose} />
      <aside className="sheet" role="dialog" aria-modal="true">
        <div className="sheet__head">
          <h2>{title}</h2>
          <button className="icon-btn" onClick={onClose} aria-label="Yopish">
            <Ic name="close" />
          </button>
        </div>
        <div className="sheet__body">{children}</div>
        {footer && <div className="sheet__foot">{footer}</div>}
      </aside>
    </>
  );
}

/** Qisqa xabar (pastda, 2.5 soniya). */
export function useToast(): [ReactNode, (msg: string) => void] {
  const [msg, setMsg] = useState<string | null>(null);
  useEffect(() => {
    if (!msg) return;
    const t = window.setTimeout(() => setMsg(null), 2500);
    return () => window.clearTimeout(t);
  }, [msg]);
  return [msg ? <div className="toast" role="status">{msg}</div> : null, setMsg];
}
