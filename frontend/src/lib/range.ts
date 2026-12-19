// Sana oralig'i (filter). Toshkent UTC+5, yozgi vaqt yo'q — shuning uchun
// kun chegarasini oddiy arifmetika bilan hisoblash mumkin.

const TZ_OFFSET_MS = 5 * 3600 * 1000;
const DAY_MS = 24 * 3600 * 1000;

export type RangeKey = "today" | "yesterday" | "7d" | "30d" | "90d" | "month" | "year";

export const RANGE_PRESETS: { key: RangeKey; label: string }[] = [
  { key: "today", label: "Bugun" },
  { key: "yesterday", label: "Kecha" },
  { key: "7d", label: "Oxirgi 7 kun" },
  { key: "30d", label: "Oxirgi 30 kun" },
  { key: "90d", label: "Oxirgi 90 kun" },
  { key: "month", label: "Shu oy" },
  { key: "year", label: "Shu yil" },
];

export interface DateRange {
  key: RangeKey;
  from: Date;
  to: Date;
}

/** Toshkent vaqti bo'yicha kun boshi (00:00) */
export function startOfDay(d: Date): Date {
  const local = d.getTime() + TZ_OFFSET_MS;
  return new Date(local - (local % DAY_MS) - TZ_OFFSET_MS);
}

export const addDays = (d: Date, days: number) => new Date(d.getTime() + days * DAY_MS);

export function resolveRange(key: RangeKey, now = new Date()): DateRange {
  const today = startOfDay(now);
  const tomorrow = addDays(today, 1);
  // Toshkent vaqtidagi yil va oy
  const local = new Date(now.getTime() + TZ_OFFSET_MS);
  const y = local.getUTCFullYear();
  const m = local.getUTCMonth();
  const tashkent = (year: number, month: number) => new Date(Date.UTC(year, month, 1) - TZ_OFFSET_MS);

  switch (key) {
    case "today":
      return { key, from: today, to: tomorrow };
    case "yesterday":
      return { key, from: addDays(today, -1), to: today };
    case "7d":
      return { key, from: addDays(tomorrow, -7), to: tomorrow };
    case "30d":
      return { key, from: addDays(tomorrow, -30), to: tomorrow };
    case "90d":
      return { key, from: addDays(tomorrow, -90), to: tomorrow };
    case "month":
      return { key, from: tashkent(y, m), to: tomorrow };
    case "year":
      return { key, from: tashkent(y, 0), to: tomorrow };
  }
}

export const isRangeKey = (v: string | null): v is RangeKey => RANGE_PRESETS.some((p) => p.key === v);

/** Oraliq kunlari (timeline'da har kun alohida qator) */
export function eachDay(from: Date, to: Date): Date[] {
  const days: Date[] = [];
  for (let d = startOfDay(from); d < to; d = addDays(d, 1)) days.push(d);
  return days;
}

export const rangeDays = (r: { from: Date; to: Date }) => Math.round((r.to.getTime() - r.from.getTime()) / DAY_MS);
