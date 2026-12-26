import { useState, type ReactNode } from "react";

interface CardProps {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  /** Berilsa — "Jadval" tugmasi paydo bo'ladi: grafik qiymatlarini tooltip'siz ham o'qish mumkin. */
  table?: ReactNode;
  /** Ma'lumot qayta yuklanmoqda — eski grafik xira ko'rinadi (sakrash yo'q). */
  loading?: boolean;
  error?: string | null;
  empty?: boolean;
  /** Bo'sh holat matni (standart: "Bu davr uchun ma'lumot yo'q") */
  emptyText?: string;
  children: ReactNode;
}

export function Card({ title, subtitle, actions, table, loading, error, empty, emptyText, children }: CardProps) {
  const [showTable, setShowTable] = useState(false);
  return (
    <section className="card">
      <header className="card-head">
        <div>
          <h2>{title}</h2>
          {subtitle && <p className="muted small">{subtitle}</p>}
        </div>
        <div className="card-actions">
          {actions}
          {table && !empty && (
            <button className="btn-ghost" onClick={() => setShowTable((v) => !v)} aria-pressed={showTable}>
              {showTable ? "Grafik" : "Jadval"}
            </button>
          )}
        </div>
      </header>
      <div className={loading ? "card-body is-loading" : "card-body"}>
        {error ? (
          <p className="error">{error}</p>
        ) : empty ? (
          <p className="muted empty">{loading ? "Yuklanmoqda…" : (emptyText ?? "Bu davr uchun ma'lumot yo'q")}</p>
        ) : showTable && table ? (
          <div className="table-wrap">{table}</div>
        ) : (
          children
        )}
      </div>
    </section>
  );
}
