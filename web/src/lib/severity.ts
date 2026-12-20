// Darajalar: xavf darajasi (Xavflar sahifasi) va hodisa darajasi (Loglar). Rang + nom birga —
// holat hech qachon faqat rang bilan ifodalanmaydi.

import type { AlertSeverity, EventItem } from "../api/types";

/** Xavf darajalari — eng jiddiysidan. Darajani server ogohlantirish turidan aniqlaydi (alerts.go). */
export const SEVERITY_ORDER: AlertSeverity[] = ["critical", "high", "medium", "low"];

export const SEVERITY_META: Record<AlertSeverity, { label: string; color: string; hint: string }> = {
  critical: { label: "Kritik", color: "var(--status-critical)", hint: "Agent fayli o'chirilgan yoki soxta buyruq — agent ataylab buzilmoqda" },
  high: { label: "Yuqori", color: "var(--status-serious)", hint: "Himoya buzilishi yoki komponent olib tashlangan" },
  medium: { label: "O'rta", color: "var(--status-warning)", hint: "Komponent almashtirilgan yoki yangilanish o'rnatilmagan" },
  low: { label: "Past", color: "var(--outline)", hint: "Yangi komponent qo'shilgan" },
};

export type EventLevel = EventItem["level"];
export const LEVEL_ORDER: EventLevel[] = ["error", "warn", "info"];

/** Hodisa darajasi ranglari (gistogramma va belgilar) */
export const LEVEL_COLOR: Record<EventLevel, string> = {
  info: "var(--series-1)",
  warn: "var(--status-warning)",
  error: "var(--status-critical)",
};
