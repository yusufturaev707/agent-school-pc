import type { Condition, DeviceStatus, SegmentState } from "../api/types";

/**
 * Holat ranglari — "status" palitrasi (yaxshi / ogohlantirish / xavfli).
 * Rang hech qachon yolg'iz kelmaydi: har doim belgi (ikonka) + matn bilan.
 * CSS o'zgaruvchilari styles.css da (yorug' va qorong'i rejim uchun).
 */
export const STATUS_META: Record<DeviceStatus, { label: string; color: string; icon: IconName }> = {
  online: { label: "Onlayn", color: "var(--status-good)", icon: "check" },
  // Kompyuter yoniqmi yoki o'chiqmi — noma'lum (internet, tok yoki agent): "yoniq" deb da'vo qilmaymiz
  no_connection: { label: "Aloqa yo'q", color: "var(--status-warning)", icon: "alert" },
  offline: { label: "O'chiq", color: "var(--state-off)", icon: "power" },
};

/** offline + reason "sleep" — kompyuter uyqu rejimida (statistikada "O'chiq"qa kiradi). */
const SLEEP_META = { label: "Uyqu rejimida", color: "#6a4ce2", icon: "moon" } as const;
const NO_CONNECTION_HINT = "Aloqa kutilmaganda uzilgan: kompyuter yoniq yoki o'chiqligi noma'lum";

export const SEGMENT_META: Record<SegmentState, { label: string; color: string; icon: IconName }> = {
  on: { label: "Yoniq", color: "var(--status-good)", icon: "check" },
  on_no_connection: { label: "Yoniq, aloqa yo'q", color: "var(--status-warning)", icon: "alert" },
  off: { label: "O'chiq", color: "var(--state-off)", icon: "power" },
  unknown: { label: "Noma'lum", color: "var(--state-unknown)", icon: "question" },
};

/** Bu bo'lakda kompyuter aniq yoniq bo'lganmi. */
export const isOnSegment = (s: { state: SegmentState }) => s.state === "on" || s.state === "on_no_connection";

type IconName = "check" | "alert" | "power" | "cross" | "moon" | "question";

export function Icon({ name, color }: { name: IconName; color: string }) {
  const paths: Record<IconName, string> = {
    check: "M4 8.5l2.5 2.5L12 5.5",
    alert: "M8 4v5M8 11.5v.5",
    power: "M8 3v5M5 5a4.5 4.5 0 1 0 6 0",
    cross: "M5 5l6 6M11 5l-6 6",
    moon: "M10.8 9.6A4 4 0 1 1 6.9 4.4a3.2 3.2 0 0 0 3.9 5.2z",
    question: "M6 6.2a2 2 0 1 1 2.9 1.8c-.6.3-.9.7-.9 1.3M8 11.6v.4",
  };
  return (
    <svg className="icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
      <circle cx="8" cy="8" r="7.5" fill={color} />
      <path d={paths[name]} stroke="var(--on-status)" strokeWidth="1.8" fill="none" strokeLinecap="round" />
    </svg>
  );
}

/** reason — holat sababi (status_reason), ma'lum bo'lsa: uyqudagi kompyuter alohida ko'rinadi. */
export function StatusBadge({ status, reason }: { status: DeviceStatus; reason?: string }) {
  const m = status === "offline" && reason === "sleep" ? SLEEP_META : STATUS_META[status];
  return (
    <span className="badge" title={status === "no_connection" ? NO_CONNECTION_HINT : undefined}>
      <Icon name={m.icon} color={m.color} />
      {m.label}
    </span>
  );
}

export function ConditionBadge({ condition }: { condition: Condition }) {
  if (condition === "working") return <span className="muted">Ishchi</span>;
  return (
    <span className="badge">
      <Icon name="cross" color="var(--status-critical)" />
      Nosoz
    </span>
  );
}

/** Legenda: rangli belgi + nom (matn doim matn rangida). */
export function Legend({ items }: { items: { label: string; color: string; icon: IconName }[] }) {
  return (
    <ul className="legend">
      {items.map((it) => (
        <li key={it.label}>
          <Icon name={it.icon} color={it.color} />
          {it.label}
        </li>
      ))}
    </ul>
  );
}
