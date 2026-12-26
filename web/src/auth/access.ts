// Kim qaysi sahifani ko'radi — yagona joy. Marshrutlar (App), menyu (Shell) va qidiruv shundan foydalanadi.
// Server har so'rovda ruxsatni o'zi tekshiradi; bu yerda faqat foydalanuvchiga ochilmaydigan narsani ko'rsatmaymiz.

import type { Level, Permission, User } from "../api/types";

export const LEVEL_LABEL: Record<Level, string> = { republic: "Respublika", region: "Viloyat", district: "Tuman", school: "Maktab" };

/** Foydalanuvchida ruxsatlardan kamida bittasi bormi. */
export function can(user: Pick<User, "permissions"> | null | undefined, ...perms: Permission[]): boolean {
  return !!user && perms.some((p) => user.permissions.includes(p));
}

interface RouteRule {
  /** Shulardan kamida bittasi kerak */
  perms: Permission[];
  /** Qaysi darajalarda ma'noli (masalan, maktab foydalanuvchisiga "Tumanlar" sahifasi kerak emas) */
  levels?: Level[];
}

export const ROUTES: Record<string, RouteRule> = {
  "/": { perms: ["dashboard.view"] },
  "/command": { perms: ["dashboard.view"] },
  "/analytics": { perms: ["analytics.view"] },
  "/explore": { perms: ["dashboard.view"] },
  "/districts": { perms: ["dashboard.view"], levels: ["republic", "region"] },
  "/schools": { perms: ["dashboard.view"], levels: ["republic", "region", "district"] },
  "/map": { perms: ["map.view"] },
  "/devices": { perms: ["devices.view"] },
  "/org": { perms: ["org.manage"], levels: ["republic", "region", "district"] },
  "/alerts": { perms: ["alerts.view"] },
  "/logs": { perms: ["events.view"] },
  "/updates": { perms: ["updates.view"], levels: ["republic"] },
  "/users": { perms: ["users.view"] },
  "/roles": { perms: ["users.view", "roles.manage"] },
};

/** Foydalanuvchi shu sahifani ochishi mumkinmi. */
export function canOpen(user: User, path: string): boolean {
  const rule = ROUTES[path];
  if (!rule) return true;
  return can(user, ...rule.perms) && (!rule.levels || rule.levels.includes(user.level));
}

/** Bosh sahifa ruxsati yo'q bo'lsa — birinchi ochiladigan sahifa (menyu tartibida). */
export function homePath(user: User): string | null {
  return Object.keys(ROUTES).find((p) => canOpen(user, p)) ?? null;
}

/** Foydalanuvchi doirasi matni: "Toshkent viloyati" emas, faqat daraja — nomlar boshqa joyda yuklanadi. */
export function scopeLabel(user: User): string {
  return `${LEVEL_LABEL[user.level]} darajasi`;
}
