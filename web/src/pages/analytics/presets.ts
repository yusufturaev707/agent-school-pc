import type { IconName } from "../../components/Icon";
import type { Report } from "./report";

/** Tayyor hisobotlar — bir bosishda ochiladi, keyin istalgancha o'zgartirish mumkin. */
export interface Preset {
  id: string;
  title: string;
  desc: string;
  icon: IconName;
  report: Partial<Report> & Pick<Report, "metrics" | "dims">;
}

export const PRESETS: Preset[] = [
  { id: "regions-online", title: "Hududlar bo'yicha onlayn ulushi", desc: "Xaritada va reytingda", icon: "map", report: { metrics: ["online_pct", "devices", "online"], dims: ["region"], chart: "map" } },
  { id: "hourly", title: "Kun soatlari bo'yicha faollik", desc: "Kompyuterlar qaysi soatlarda yoqiladi", icon: "clock", report: { metrics: ["active_devices"], dims: ["hour_of_day"], range: "7d", chart: "area" } },
  { id: "week-heat", title: "Hafta kuni × soat", desc: "Ish soatlari issiqlik xaritasi", icon: "grid", report: { metrics: ["uptime_hours"], dims: ["hour_of_day", "weekday"], range: "30d", chart: "heatmap" } },
  { id: "top-apps", title: "Eng ko'p ishlatiladigan dasturlar", desc: "Faol oynada o'tkazilgan vaqt", icon: "apps", report: { metrics: ["app_hours", "app_devices"], dims: ["app"], range: "7d", chart: "bar", limit: 20 } },
  { id: "apps-trend", title: "Dasturlar dinamikasi", desc: "Kunlar bo'yicha eng mashhur dasturlar", icon: "line", report: { metrics: ["app_hours"], dims: ["day", "app"], range: "30d", chart: "line", limit: 2000 } },
  { id: "uptime-daily", title: "Kunlik o'rtacha ish vaqti", desc: "Bir kompyuter kuniga necha soat ishlaydi", icon: "trend", report: { metrics: ["avg_uptime_hours"], dims: ["day"], range: "30d", chart: "line" } },
  { id: "ram", title: "RAM hajmi bo'yicha", desc: "Kompyuterlar parki: xotira", icon: "ram", report: { metrics: ["devices", "online"], dims: ["ram_size"], chart: "bar" } },
  { id: "disk", title: "Disk hajmi bo'yicha", desc: "Kompyuterlar parki: disk", icon: "disk", report: { metrics: ["devices"], dims: ["disk_size"], chart: "donut" } },
  { id: "cpu", title: "Protsessor modellari", desc: "Eng ko'p uchraydigan CPU'lar", icon: "cpu", report: { metrics: ["devices"], dims: ["cpu_model"], chart: "bar", limit: 20 } },
  { id: "os-version", title: "OS versiyalari", desc: "Windows / Linux versiyalari", icon: "monitor", report: { metrics: ["devices"], dims: ["os_version"], chart: "bar", limit: 20 } },
  { id: "alerts-trend", title: "Ogohlantirishlar dinamikasi", desc: "Kunlar va toifalar bo'yicha", icon: "alert", report: { metrics: ["alerts"], dims: ["day", "alert_category"], range: "30d", chart: "column", limit: 2000 } },
  { id: "unclean", title: "Kutilmagan o'chishlar", desc: "Tok o'chishi — hududlar bo'yicha", icon: "power", report: { metrics: ["unclean_shutdowns", "boots"], dims: ["region"], range: "30d", chart: "bar" } },
  { id: "updates", title: "Agent yangilanishlari", desc: "Versiyalar bo'yicha natija", icon: "upload", report: { metrics: ["updates_installed", "updates_rolled_back", "updates_failed"], dims: ["update_version"], range: "90d", chart: "bar" } },
  { id: "software", title: "O'rnatilgan dasturlar", desc: "Qaysi dastur nechta kompyuterda", icon: "layers", report: { metrics: ["software_devices"], dims: ["software_name"], chart: "bar", limit: 30 } },
];
