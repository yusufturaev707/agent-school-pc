import { type DistrictProps, type GeoBoundaries, type RegionProps, districtKey } from "../api/geo";
import type { OrgItem, OrgKind } from "../api/org";
import { geoIdFor } from "../components/charts/RegionMap";
import { byName, foldName } from "./text";

/*
 * Viloyat, tuman va maktab kiritishni tezlashtiruvchi takliflar (OrgForm uchun). Faqat hisob-kitob — so'rov yo'q.
 *
 *   viloyat — rasmiy 14 hudud ro'yxatidan: nomi va xarita taniydigan kodi birga to'ladi;
 *   tuman   — shu viloyatning rasmiy tumanlari (public/geo/uz-districts.json): nomi va SOATO kodi;
 *   maktab  — "N-son maktab" ko'rinishidagi nom va tumanda ishlatilayotgan kod uslubiga mos kod.
 *
 * Takliflar majburiy emas: istalgan nom va kodni qo'lda yozish mumkin.
 */

/** Lotincha kod: "Qashqadaryo viloyati" → "qashqadaryo-viloyati" */
export const slug = (s: string, max: number) =>
  foldName(s)
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, max)
    .replace(/^-+|-+$/g, "");

// ---------------------------------------------------------------- viloyat

/** Bazadagi viloyat → rasmiy ro'yxatdagi hudud (avval kod, bo'lmasa nom bo'yicha) */
export function catalogRegion(geo: GeoBoundaries | null, code: string | undefined, name: string | undefined): RegionProps | undefined {
  const all = geo?.regions.features.map((f) => f.properties) ?? [];
  const id = geoIdFor(code);
  return all.find((r) => r.id === id) ?? (name ? all.find((r) => foldName(r.name) === foldName(name)) : undefined);
}

/** Hali qo'shilmagan rasmiy hududlar */
export function missingRegions(geo: GeoBoundaries | null, have: OrgItem[]): RegionProps[] {
  if (!geo) return [];
  const taken = new Set(have.map((r) => catalogRegion(geo, r.code, r.name)?.id));
  return geo.regions.features
    .map((f) => f.properties)
    .filter((r) => !taken.has(r.id))
    .sort(byName);
}

// ---------------------------------------------------------------- tuman

/** Bazadagi tuman → rasmiy ro'yxatdagi tuman (SOATO yoki shu viloyat ichida nom bo'yicha) */
export function catalogDistrict(list: DistrictProps[], code: string | undefined, name: string | undefined): DistrictProps | undefined {
  return (code ? list.find((d) => d.soato === code) : undefined) ?? (name ? list.find((d) => districtKey(d.name) === districtKey(name)) : undefined);
}

export const regionDistricts = (geo: GeoBoundaries | null, region: RegionProps | undefined): DistrictProps[] =>
  geo && region ? geo.districts.features.map((f) => f.properties).filter((d) => d.region === region.id) : [];

export function missingDistricts(list: DistrictProps[], have: OrgItem[]): DistrictProps[] {
  const taken = new Set(have.map((d) => catalogDistrict(list, d.code, d.name)?.id));
  return list.filter((d) => !taken.has(d.id)).sort(byName);
}

// ---------------------------------------------------------------- maktab

/** Maktab turlari — raqam yozilganda taklif qilinadi ("15" → "15-son maktab", "15-son IDUM" ...) */
const SCHOOL_TYPES = ["maktab", "IDUM", "maktab-internat", "maktab filiali"];
const numberOf = (name: string) => {
  const m = /^(\d{1,4})\s*-/.exec(name.trim());
  return m ? Number(m[1]) : null;
};

/** Nom boshidagi raqamga mos to'liq nomlar. Raqam yozilmagan yoki nom to'liq yozib bo'lingan bo'lsa — bo'sh. */
export function schoolNameOptions(text: string): string[] {
  const m = /^(\d{1,4})\s*-?\s*(.*)$/.exec(text.trim());
  if (!m) return [];
  const rest = foldName(m[2]).replace(/^son\s*/, "");
  return SCHOOL_TYPES.filter((t) => foldName(t).startsWith(rest) || "son".startsWith(foldName(m[2]))).map((t) => `${Number(m[1])}-son ${t}`);
}

/** Tumanda hali yo'q raqamlar: ketma-ketlikdagi bo'sh joylar va eng oxirgisidan keyingisi */
export function nextSchoolNames(siblings: OrgItem[], limit = 4): string[] {
  const used = new Set(siblings.map((s) => numberOf(s.name)).filter((n): n is number => n !== null && n > 0));
  // Oxirgi raqam — ro'yxatdan keskin ajralib turadigan bitta raqam (masalan 300) hisobni buzmasin
  const sorted = [...used].sort((a, b) => a - b);
  let last = 0;
  for (const n of sorted) if (n - last <= 25) last = n;
  const out: number[] = [];
  for (let n = 1; n < last && out.length < limit - 1; n++) if (!used.has(n)) out.push(n);
  for (let n = last + 1; out.length < limit; n++) if (!used.has(n)) out.push(n);
  return out.map((n) => `${n}-son maktab`);
}

/**
 * Maktab kodi. Tumanda raqamli kodlar bor bo'lsa (AND-001 — "1-son maktab"), o'sha uslub davom ettiriladi;
 * bo'lmasa — tuman kodi va maktab raqami: 1703202-12. Band bo'lsa, oxiriga -2, -3 ... qo'shiladi.
 */
function schoolCode(name: string, districtCode: string | undefined, siblings: OrgItem[]): string {
  const num = numberOf(name);
  const styles = new Map<string, { prefix: string; width: number; n: number }>();
  for (const s of siblings) {
    const m = /^(.*?)(\d+)$/.exec(s.code);
    if (!m || Number(m[2]) !== numberOf(s.name)) continue; // koddagi raqam maktab raqami bo'lgandagina uslub hisoblanadi
    const width = m[2].startsWith("0") ? m[2].length : 0;
    const key = `${m[1]}|${width}`;
    styles.set(key, { prefix: m[1], width, n: (styles.get(key)?.n ?? 0) + 1 });
  }
  const style = [...styles.values()].sort((a, b) => b.n - a.n || b.width - a.width)[0];
  const prefix = style?.prefix ?? (districtCode ? `${districtCode}-` : "maktab-");
  const branch = /filial/i.test(name) ? "-f" : "";
  const tail = num !== null ? String(num).padStart(style?.width ?? 0, "0") + branch : slug(name, 32 - prefix.length);
  if (!tail) return "";
  const base = (prefix + tail).slice(0, 32).replace(/[-_.]+$/, "");
  const taken = new Set(siblings.map((s) => s.code));
  if (!taken.has(base)) return base;
  for (let i = 2; i < 100; i++) {
    const c = `${base.slice(0, 32 - String(i).length - 1)}-${i}`;
    if (!taken.has(c)) return c;
  }
  return base;
}

/** Nomga mos kod. Ishonchli taklif bo'lmasa — bo'sh (foydalanuvchi o'zi yozadi). */
export function suggestCode(
  kind: OrgKind,
  name: string,
  ctx: { geo: GeoBoundaries | null; districts: DistrictProps[]; districtCode?: string; siblings: OrgItem[] },
): string {
  if (name.trim().length < 2) return "";
  if (kind === "region") return catalogRegion(ctx.geo, undefined, name)?.code ?? slug(name.replace(/\s+(viloyati|respublikasi)\s*$/i, ""), 16);
  if (kind === "district") return catalogDistrict(ctx.districts, undefined, name)?.soato ?? "";
  return schoolCode(name, ctx.districtCode, ctx.siblings);
}

// ---------------------------------------------------------------- koordinata

export interface LatLon {
  lat: number;
  lon: number;
}

const round6 = (n: number) => Math.round(n * 1e6) / 1e6;
/** 6 xona ≈ 10 sm — maktab nuqtasi uchun yetarli */
export const roundPoint = (p: LatLon): LatLon => ({ lat: round6(p.lat), lon: round6(p.lon) });
export const formatCoords = (p: LatLon) => `${round6(p.lat)}, ${round6(p.lon)}`;

/** Server chegarasi bilan bir xil: internal/server/api/geo.go (validLocation) */
const inUz = (lat: number, lon: number) => lat >= 37 && lat <= 46 && lon >= 55 && lon <= 74;

/**
 * Koordinata matni → nuqta. Qabul qilinadi: "41.3111, 69.2797", "41,3111 69,2797", Google Maps va Yandex havolasi.
 * Tartib muhim emas: O'zbekistonda kenglik (37–46) va uzunlik (55–74) oralig'i kesishmaydi.
 */
export function parseCoords(text: string): LatLon | null {
  const link = /!3d([\d.]+)!4d([\d.]+)/.exec(text) ?? /@([\d.]+),([\d.]+)/.exec(text) ?? /[?&](?:ll|q|query|center|pt)=([\d.]+)(?:,|%2C)([\d.]+)/i.exec(text);
  const nums = link ? [link[1], link[2]] : (/^https?:/i.test(text.trim()) ? [] : (text.match(/\d+(?:[.,]\d+)?/g) ?? []));
  if (nums.length !== 2) return null;
  const [a, b] = nums.map((x) => Number(x.replace(",", ".")));
  if (inUz(a, b)) return roundPoint({ lat: a, lon: b });
  if (inUz(b, a)) return roundPoint({ lat: b, lon: a });
  return null;
}
