import type { ReactNode } from "react";

/** Bitta muhim raqam: sarlavha, qiymat va (ixtiyoriy) izoh. */
export function StatTile({ label, value, note, icon }: { label: string; value: ReactNode; note?: ReactNode; icon?: ReactNode }) {
  return (
    <div className="tile">
      <div className="tile-label">
        {icon}
        {label}
      </div>
      <div className="tile-value">{value}</div>
      {note && <div className="tile-note muted">{note}</div>}
    </div>
  );
}
