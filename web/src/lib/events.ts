// Hodisalar lentasi (GET /api/events): har bir hodisaning o'zbekcha nomi va ikonkasi.
// Umumiy panel va Loglar sahifasi shu bitta qoidadan foydalanadi.

import type { IconName } from "../components/Icon";
import type { EventItem } from "../api/types";
import { ALERT_LABEL, CATEGORY_LABEL } from "./labels";

const STATUS_TITLE: Record<string, string> = { online: "Onlayn bo'ldi", offline: "O'chirildi", no_connection: "Aloqa uzildi" };

/** status_events.reason — nega holat o'zgardi */
export const REASON_LABEL: Record<string, string> = {
  connect: "serverga ulandi",
  heartbeat: "signal qayta keldi",
  shutdown: "kompyuter o'chirildi",
  sleep: "kompyuter uyquga ketdi",
  agent_stop: "agent to'xtatildi",
  disconnect: "ulanish uzildi",
  timeout: "signal kelmay qoldi",
};

export const LEVEL_LABEL: Record<EventItem["level"], string> = { info: "Ma'lumot", warn: "Ogohlantirish", error: "Xato" };
export const TYPE_LABEL: Record<EventItem["type"], string> = { status: "Holat", alert: "Ogohlantirish", log: "Agent logi" };

export function describeEvent(e: EventItem): { title: string; detail: string; icon: IconName } {
  if (e.type === "alert") {
    return { title: ALERT_LABEL[e.kind] ?? e.kind, detail: CATEGORY_LABEL[e.category ?? ""] ?? e.category ?? "", icon: "alert" };
  }
  if (e.type === "log") return { title: e.message || "Agent logi", detail: `Agent logi · ${e.kind}`, icon: "bell" };
  if (e.kind === "offline" && e.message === "sleep") return { title: "Uyqu rejimiga o'tdi", detail: REASON_LABEL.sleep, icon: "moon" };
  const icon: IconName = e.kind === "online" ? "wifi" : e.kind === "offline" ? "power" : "wifiOff";
  return { title: STATUS_TITLE[e.kind] ?? e.kind, detail: REASON_LABEL[e.message ?? ""] ?? e.message ?? "", icon };
}
