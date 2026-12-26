import { api } from "./client";
import type { Level, Permission } from "./types";

/*
 * Foydalanuvchilar va rollar API. Backend: internal/server/api/users.go
 * Ruxsat va doirani server tekshiradi; can_manage / can_assign / can_edit — faqat tugmalarni ko'rsatish uchun.
 */

export interface UserInput {
  username?: string; // faqat yaratishda (login keyin o'zgarmaydi)
  password?: string; // faqat yaratishda
  full_name: string;
  role_id: number;
  region_id?: number | null;
  district_id?: number | null;
  school_id?: number | null;
  is_active?: boolean;
}

export const createUser = (b: UserInput) => api<{ id: number }>("/api/users", { method: "POST", body: b });
export const updateUser = (id: number, b: UserInput) => api<{ ok: boolean }>(`/api/users/${id}`, { method: "PUT", body: b });
export const resetUserPassword = (id: number, password: string) => api<{ ok: boolean }>(`/api/users/${id}/password`, { method: "PUT", body: { password } });
export const deleteUser = (id: number) => api<unknown>(`/api/users/${id}`, { method: "DELETE" });

export interface RoleInput {
  name: string;
  description: string;
  level: Level;
  permissions: Permission[];
}

export const createRole = (b: RoleInput) => api<{ id: number }>("/api/roles", { method: "POST", body: b });
export const updateRole = (id: number, b: RoleInput) => api<{ ok: boolean }>(`/api/roles/${id}`, { method: "PUT", body: b });
export const deleteRole = (id: number) => api<unknown>(`/api/roles/${id}`, { method: "DELETE" });

/** Daraja: kim qaysi ma'lumotni ko'radi (rol tanlashda izoh). */
export const LEVEL_SCOPE_HINT: Record<Level, string> = {
  republic: "Butun respublika ma'lumotlari",
  region: "Faqat biriktirilgan viloyat",
  district: "Faqat biriktirilgan tuman",
  school: "Faqat biriktirilgan maktab",
};
