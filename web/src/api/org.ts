import { api, qs } from "./client";
import type { Level } from "./types";

/*
 * Tuzilmani boshqarish API (viloyat / tuman / maktab CRUD). Backend: internal/server/api/org.go
 * Huquqni server tekshiradi; `can_manage` — tugmalarni ko'rsatish yoki yashirish uchun.
 */

export type OrgKind = "region" | "district" | "school";

export interface OrgItem {
  id: number;
  code: string;
  name: string;
  region_id?: number;
  district_id?: number;
  latitude?: number;
  longitude?: number;
  /** viloyat — tumanlar, tuman — maktablar soni */
  children: number;
  schools: number;
  devices: number;
  users: number;
}

export interface OrgChildren {
  level: OrgKind | null;
  items: OrgItem[];
  can_manage: boolean;
}

export interface OrgInput {
  code: string;
  name: string;
  region_id?: number;
  district_id?: number;
  latitude?: number | null;
  longitude?: number | null;
}

const PATH: Record<OrgKind, string> = { region: "regions", district: "districts", school: "schools" };

export const orgChildrenPath = (level: Level, id?: number | string | null) =>
  `/api/org/children${qs(level === "republic" ? { level } : { level, id: id ?? undefined })}`;

export const fetchOrgChildren = (level: Level, id?: number | string | null) => api<OrgChildren>(orgChildrenPath(level, id));

export const createOrg = (kind: OrgKind, body: OrgInput) => api<{ id: number }>(`/api/org/${PATH[kind]}`, { method: "POST", body });

export const updateOrg = (kind: OrgKind, id: number, body: OrgInput) =>
  api<{ ok: boolean; moved_devices?: number }>(`/api/org/${PATH[kind]}/${id}`, { method: "PUT", body });

export const deleteOrg = (kind: OrgKind, id: number) => api<{ ok: boolean }>(`/api/org/${PATH[kind]}/${id}`, { method: "DELETE" });

/** Matnlar (bir joyda — sahifada qayta-qayta yozmaslik uchun) */
export const ORG_TEXT: Record<OrgKind, { one: string; many: string; add: string; child?: string; codeHint: string; codePattern: string }> = {
  region: {
    one: "viloyat",
    many: "Viloyatlar",
    add: "Viloyat qo'shish",
    child: "Tumanlar",
    codeHint: "Kichik lotin harflari: andijon, toshkent-sh … (xaritada viloyat shu kod bilan topiladi)",
    codePattern: "[a-z0-9][a-z0-9_\\-]{0,15}",
  },
  district: {
    one: "tuman",
    many: "Tumanlar",
    add: "Tuman qo'shish",
    child: "Maktablar",
    codeHint: "SOATO kodi tavsiya etiladi (masalan 1703202) — xaritadagi tuman chegarasiga avtomatik bog'lanadi",
    codePattern: "[A-Za-z0-9][A-Za-z0-9_.\\-]{0,15}",
  },
  school: {
    one: "maktab",
    many: "Maktablar",
    add: "Maktab qo'shish",
    codeHint: "Masalan: AND-001. Tuman ichida takrorlanmasin",
    codePattern: "[A-Za-z0-9][A-Za-z0-9_.\\-]{0,31}",
  },
};
