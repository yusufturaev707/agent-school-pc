import type { AlertSeverity } from "../api/types";
import { fmtNumber } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL } from "../lib/labels";
import { SEVERITY_META } from "../lib/severity";
import { Ic } from "./Icon";

export interface AlertKindRow {
  category: string;
  kind: string;
  alerts: number;
  devices: number;
  severity?: AlertSeverity;
}

/**
 * Ogohlantirishlar turi bo'yicha ro'yxat: toifa ikonkasi, nom, son, ustun va nechta kompyuterda.
 * Ustun rangi — xavf darajasi (bo'lsa), aks holda "kritik" rangi. Boshqaruv markazi va Xavflar sahifasida.
 */
export function AlertKinds({ items }: { items: AlertKindRow[] }) {
  const max = Math.max(1, ...items.map((a) => a.alerts));
  return (
    <ul className="alert-kinds">
      {items.map((a) => (
        <li key={a.category + a.kind}>
          <span className={`alert-kinds__ic cat-${a.category}`}>
            <Ic name={a.category === "hardware" ? "cpu" : a.category === "update" ? "upload" : "shield"} size="xs" />
          </span>
          <span className="alert-kinds__body">
            <span className="alert-kinds__head">
              <span className="alert-kinds__name" title={CATEGORY_LABEL[a.category] ?? a.category}>
                {ALERT_LABEL[a.kind] ?? a.kind}
              </span>
              <b className="num">{fmtNumber(a.alerts)}</b>
            </span>
            <span className="meter">
              <span style={{ width: `${(a.alerts / max) * 100}%`, background: a.severity ? SEVERITY_META[a.severity].color : "var(--status-critical)" }} />
            </span>
            <small className="muted">
              {fmtNumber(a.devices)} ta kompyuterda{a.severity ? ` · ${SEVERITY_META[a.severity].label.toLowerCase()} daraja` : ""}
            </small>
          </span>
        </li>
      ))}
    </ul>
  );
}
