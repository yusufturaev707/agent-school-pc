import type { GeoSchool } from "../api/geo";

/*
 * Maktab holati — xaritadagi nuqta rangi, jadvaldagi chip va "Holat" filtri uchun bitta qoida:
 * kompyuterlarining qancha qismi hozir onlayn. Xarita (GeoMap) ham shu yerdan oladi.
 */
export type SchoolState = "good" | "warning" | "critical" | "none";
export const SCHOOL_STATE_ORDER: SchoolState[] = ["critical", "warning", "good", "none"];
export const SCHOOL_STATE: Record<SchoolState, { label: string; short: string; color: string; chip: string }> = {
  good: { label: "Ko'pi onlayn (80% va ko'p)", short: "Ko'pi onlayn", color: "var(--status-good)", chip: "chip--success" },
  warning: { label: "Qisman onlayn (40–80%)", short: "Qisman onlayn", color: "var(--status-warning)", chip: "chip--warning" },
  critical: { label: "Kam onlayn (40% dan kam)", short: "Kam onlayn", color: "var(--status-critical)", chip: "chip--error" },
  none: { label: "Kompyuter yo'q", short: "Kompyuter yo'q", color: "var(--state-off)", chip: "" },
};
export function schoolState(s: Pick<GeoSchool, "devices" | "online">): SchoolState {
  if (!s.devices) return "none";
  const share = s.online / s.devices;
  return share >= 0.8 ? "good" : share >= 0.4 ? "warning" : "critical";
}

/** Onlayn ulush rangi (tuman va maktab uchun bir xil chegaralar: 80% / 40%) */
export const shareColor = (pct: number) => (pct >= 80 ? "var(--status-good)" : pct >= 40 ? "var(--status-warning)" : "var(--status-critical)");
