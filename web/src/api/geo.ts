// Xarita ma'lumotlari: chegaralar (statik GeoJSON) + bazadagi tumanlar, maktablar va kompyuterlar.
import { api, qs } from "./client";
import type { Condition, DeviceStatus } from "./types";
import type { Scope } from "./analytics";

// ---------------------------------------------------------------- chegaralar (public/geo/*.json)

export type BBox = [number, number, number, number];

export interface RegionProps {
  /** Xaritadagi qisqa ID (an, bx, ... ts) */
  id: string;
  /** Bazadagi regions.code (andijon, buxoro, ...) */
  code: string;
  name: string;
  soato: string;
  /** Nom yoziladigan nuqta */
  lx: number;
  ly: number;
  bbox: BBox;
}

export interface DistrictProps {
  /** COD-AB pcode (UZB.001.003) — barqaror ID */
  id: string;
  /** Viloyatning xarita ID'si */
  region: string;
  region_code: string;
  name: string;
  city: boolean;
  /** 7 xonali SOATO (1703202) yoki null */
  soato: string | null;
  lx: number;
  ly: number;
  bbox: BBox;
}

export interface Feature<P> {
  type: "Feature";
  properties: P;
  geometry: { type: "Polygon" | "MultiPolygon"; coordinates: unknown };
}
export interface FC<P> {
  type: "FeatureCollection";
  features: Feature<P>[];
  attribution?: string;
}

export interface GeoBoundaries {
  country: FC<Record<string, never>>;
  regions: FC<RegionProps>;
  districts: FC<DistrictProps>;
  attribution: string;
}

let boundaries: Promise<GeoBoundaries> | null = null;

/** Chegaralar bir marta yuklanadi (brauzer keshida ham qoladi). */
export function loadBoundaries(): Promise<GeoBoundaries> {
  const base = import.meta.env.BASE_URL.replace(/\/$/, "");
  const get = <T,>(name: string) =>
    fetch(`${base}/geo/${name}`).then((r) => {
      if (!r.ok) throw new Error(`Xarita fayli yuklanmadi: ${name}`);
      return r.json() as Promise<T>;
    });
  boundaries ??= Promise.all([
    get<GeoBoundaries["country"]>("uz-country.json"),
    get<GeoBoundaries["regions"]>("uz-regions.json"),
    get<GeoBoundaries["districts"]>("uz-districts.json"),
  ])
    .then(([country, regions, districts]) => ({ country, regions, districts, attribution: regions.attribution ?? "" }))
    .catch((e) => {
      boundaries = null;
      throw e;
    });
  return boundaries;
}

// ---------------------------------------------------------------- server ma'lumotlari

export interface GeoDistrict {
  id: number;
  region_id: number;
  region_code: string;
  code: string;
  name: string;
  schools: number;
  located: number;
}

export interface GeoSchool {
  id: number;
  district_id: number;
  region_id: number;
  code: string;
  name: string;
  latitude: number | null;
  longitude: number | null;
  devices: number;
  online: number;
  no_connection: number;
  offline: number;
  broken: number;
  /** hal qilinmagan ogohlantirishlar */
  open_alerts: number;
}

export interface GeoDevice {
  id: string;
  school_id: number;
  hostname: string;
  status: DeviceStatus;
  condition: Condition;
  os: string;
  last_seen_at: string | null;
}

const scopeQs = (s: Scope) => qs({ level: s.level, id: s.id });

export const fetchGeoDistricts = (s: Scope = {}) => api<{ items: GeoDistrict[] }>(`/api/geo/districts${scopeQs(s)}`).then((r) => r.items);
export const fetchGeoSchools = (s: Scope = {}) => api<{ items: GeoSchool[]; truncated: boolean }>(`/api/geo/schools${scopeQs(s)}`);
export const fetchGeoDevices = (schoolIds: number[]) =>
  api<{ items: GeoDevice[] }>(`/api/geo/devices${qs({ school: schoolIds.join(",") })}`).then((r) => r.items);
export const saveSchoolLocation = (id: number, lat: number | null, lon: number | null) =>
  api<{ ok: boolean }>(`/api/geo/schools/${id}/location`, { method: "PUT", body: { latitude: lat, longitude: lon } });

// ---------------------------------------------------------------- bazadagi tuman -> xaritadagi chegara

/**
 * Tuman nomini solishtirish kaliti: kichik harf, tutuq belgilarisiz, "tumani"/"shahri" so'zlarisiz.
 * Shahar va tuman bir xil nomda bo'lishi mumkin (Termiz tumani / Termiz shahri) — shuning uchun
 * shahar kalitiga "#sh" qo'shiladi.
 */
export function districtKey(name: string): string {
  let s = name.toLocaleLowerCase("uz").normalize("NFC");
  s = s.replace(/[ʻʼ'‘’`´ʹ]/g, "");
  // kirill harflari lotin ko'rinishida yozilib qolgan holatlar (а, о, е, х, с, р)
  s = s.replace(/[аоехср]/g, (c) => ({ а: "a", о: "o", е: "e", х: "x", с: "c", р: "p" })[c] ?? c);
  const city = /(^|\s)(shahri|shahar|sh\.|city)(\s|$)/.test(s);
  s = s.replace(/(^|\s)(tumani|tuman|t\.|district|rayon|shahri|shahar|sh\.|city)(?=\s|$)/g, " ");
  s = s.replace(/[^a-z0-9]+/g, "");
  return (ALIASES[s] ?? s) + (city ? "#sh" : "");
}

/** Eski yoki boshqacha yozilgan nomlar. */
const ALIASES: Record<string, string> = { boston: "boz" };

export interface DistrictMatch {
  /** Bazadagi tuman ID -> xarita pcode */
  toGeo: Map<number, string>;
  /** xarita pcode -> bazadagi tuman */
  fromGeo: Map<string, GeoDistrict>;
  /** Xaritaga bog'lanmagan tumanlar */
  unmatched: GeoDistrict[];
}

/**
 * Bog'lash tartibi: 1) kod SOATO (1703202 / 03202) yoki pcode bilan mos; 2) shu viloyat ichida nom bo'yicha;
 * 3) butun respublikada nom bo'yicha (agar yagona bo'lsa).
 */
export function matchDistricts(geo: FC<DistrictProps>, db: GeoDistrict[], regionGeoId: (code: string) => string | undefined): DistrictMatch {
  const bySoato = new Map<string, string>();
  const byPcode = new Set<string>();
  const byRegionKey = new Map<string, string>();
  const byKey = new Map<string, string[]>();
  for (const f of geo.features) {
    const p = f.properties;
    if (p.soato) bySoato.set(p.soato, p.id);
    byPcode.add(p.id);
    const k = districtKey(p.name);
    byRegionKey.set(`${p.region}|${k}`, p.id);
    byKey.set(k, [...(byKey.get(k) ?? []), p.id]);
  }
  const toGeo = new Map<number, string>();
  const fromGeo = new Map<string, GeoDistrict>();
  const unmatched: GeoDistrict[] = [];
  for (const d of db) {
    const code = d.code.trim();
    const digits = code.replace(/\D/g, "");
    let id: string | undefined;
    if (byPcode.has(code.toUpperCase())) id = code.toUpperCase();
    else if (digits.length === 7) id = bySoato.get(digits);
    else if (digits.length === 5 && /^[0-9]{5}$/.test(code)) id = bySoato.get("17" + digits);
    if (!id) {
      const k = districtKey(d.name);
      const region = regionGeoId(d.region_code);
      id = region ? byRegionKey.get(`${region}|${k}`) : undefined;
      if (!id && byKey.get(k)?.length === 1) id = byKey.get(k)![0];
    }
    if (id && !fromGeo.has(id)) {
      toGeo.set(d.id, id);
      fromGeo.set(id, d);
    } else unmatched.push(d);
  }
  return { toGeo, fromGeo, unmatched };
}
