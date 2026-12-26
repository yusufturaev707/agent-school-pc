// Raqam, vaqt va sanalarni ko'rsatish. Hamma sanalar Toshkent vaqtida ko'rsatiladi
// (foydalanuvchi brauzeri qaysi zonada bo'lishidan qat'i nazar).

export const TIME_ZONE = "Asia/Tashkent";

const numberFmt = new Intl.NumberFormat("uz-UZ");
const dateFmt = new Intl.DateTimeFormat("uz-UZ", { timeZone: TIME_ZONE, day: "2-digit", month: "2-digit", year: "numeric" });
const dateTimeFmt = new Intl.DateTimeFormat("uz-UZ", {
  timeZone: TIME_ZONE, day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit", hour12: false,
});
const timeFmt = new Intl.DateTimeFormat("uz-UZ", { timeZone: TIME_ZONE, hour: "2-digit", minute: "2-digit", hour12: false });
const monthFmt = new Intl.DateTimeFormat("uz-UZ", { timeZone: TIME_ZONE, month: "short", year: "numeric" });
const dayShortFmt = new Intl.DateTimeFormat("uz-UZ", { timeZone: TIME_ZONE, day: "2-digit", month: "2-digit" });

export const fmtNumber = (n: number) => numberFmt.format(n); // 1 234,5
export const fmtPercent = (n: number) => `${n.toLocaleString("uz-UZ", { maximumFractionDigits: 1 })}%`;

export const fmtDate = (iso: string | null) => (iso ? dateFmt.format(new Date(iso)) : "—");
export const fmtDateTime = (iso: string | null) => (iso ? dateTimeFmt.format(new Date(iso)) : "—");
export const fmtTime = (iso: string) => timeFmt.format(new Date(iso));
export const fmtMonth = (iso: string) => monthFmt.format(new Date(iso));
export const fmtDayShort = (iso: string) => dayShortFmt.format(new Date(iso));

/** 9000 -> "2 soat 30 daq", 45 -> "45 son" */
export function fmtDuration(seconds: number): string {
  const sec = Math.round(seconds);
  if (sec < 60) return `${sec} son`;
  // Avval daqiqagacha yaxlitlaymiz: aks holda 7199 soniya "1 soat 60 daq" bo'lib chiqadi
  const min = Math.round(sec / 60);
  const h = Math.floor(min / 60);
  const m = min % 60;
  if (h === 0) return `${m} daq`;
  if (h >= 100) return `${fmtNumber(Math.round(seconds / 3600))} soat`; // katta qiymatda daqiqa ahamiyatsiz
  if (m === 0) return `${fmtNumber(h)} soat`;
  return `${fmtNumber(h)} soat ${m} daq`;
}

/** Soniyani soatga (o'qlar uchun): 5400 -> 1.5 */
export const toHours = (seconds: number) => Math.round((seconds / 3600) * 10) / 10;

export function fmtBytes(bytes: number | null): string {
  if (!bytes) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = bytes;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toLocaleString("uz-UZ", { maximumFractionDigits: i >= 3 ? 0 : 1 })} ${units[i]}`;
}

/** "Hozirgina", "5 daqiqa oldin", ... — oxirgi aloqa vaqti uchun */
export function fmtAgo(iso: string | null): string {
  if (!iso) return "hech qachon";
  const sec = (Date.now() - new Date(iso).getTime()) / 1000;
  if (sec < 90) return "hozirgina";
  if (sec < 3600) return `${Math.round(sec / 60)} daqiqa oldin`;
  if (sec < 86400) return `${Math.round(sec / 3600)} soat oldin`;
  return `${Math.round(sec / 86400)} kun oldin`;
}

/** O'q (axis) uchun "chiroyli" bo'linmalar: 0, 2, 4, 6 ... */
export function niceTicks(max: number, count = 4): number[] {
  if (max <= 0) return [0, 1];
  const raw = max / count;
  const pow = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * pow).find((s) => s >= raw) ?? raw;
  const ticks: number[] = [];
  for (let v = 0; v <= max + step * 0.999; v += step) ticks.push(Math.round(v * 1000) / 1000);
  return ticks;
}

/** Toshkent vaqti bo'yicha sana: YYYY-MM-DD (analytics so'rovlari uchun). */
export function isoDay(d: Date): string {
  const local = new Date(d.getTime() + 5 * 3600 * 1000);
  return local.toISOString().slice(0, 10);
}

/** Ko'rsatkich birligiga qarab format: count -> 1 234, percent -> 85,2%, hours -> 12,5 soat. */
export function fmtUnit(v: number | null | undefined, unit?: string): string {
  if (v === null || v === undefined) return "—";
  switch (unit) {
    case "percent":
      return fmtPercent(v);
    case "hours":
      return `${v.toLocaleString("uz-UZ", { maximumFractionDigits: v < 10 ? 1 : 0 })} soat`;
    case "gb":
      return `${v.toLocaleString("uz-UZ", { maximumFractionDigits: v < 10 ? 1 : 0 })} GB`;
    default:
      return fmtNumber(Math.round(v * 100) / 100);
  }
}

/** O'q yozuvi uchun qisqa format: 12 500 -> 12,5 ming */
export function fmtCompact(v: number): string {
  if (Math.abs(v) >= 1e6) return `${(v / 1e6).toLocaleString("uz-UZ", { maximumFractionDigits: 1 })} mln`;
  if (Math.abs(v) >= 1e4) return `${(v / 1e3).toLocaleString("uz-UZ", { maximumFractionDigits: 1 })} ming`;
  return v.toLocaleString("uz-UZ", { maximumFractionDigits: 1 });
}

export const UNIT_LABEL: Record<string, string> = { count: "soni", percent: "%", hours: "soat", gb: "GB" };
