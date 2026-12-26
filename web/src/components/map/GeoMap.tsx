import "maplibre-gl/dist/maplibre-gl.css";
import workerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?url";
import {
  AttributionControl,
  FullscreenControl,
  type GeoJSONSource,
  Map as MapLibre,
  type MapGeoJSONFeature,
  type MapMouseEvent,
  NavigationControl,
  ScaleControl,
  setWorkerUrl,
  type ExpressionSpecification,
  type StyleSpecification,
} from "maplibre-gl";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useAnalytics } from "../../api/analytics";
import { useUser } from "../../auth/AuthContext";
import {
  type BBox,
  type DistrictProps,
  type GeoBoundaries,
  type GeoDevice,
  type GeoDistrict,
  type GeoSchool,
  type RegionProps,
  fetchGeoDevices,
  fetchGeoDistricts,
  fetchGeoSchools,
  loadBoundaries,
  matchDistricts,
} from "../../api/geo";
import type { Level } from "../../api/types";
import { fmtNumber, fmtPercent, fmtUnit } from "../../lib/format";
import { UZ_ATTRIBUTION } from "../../assets/uzRegions";
import { geoIdFor } from "../charts/RegionMap";
import { SeqLegend } from "../charts/Heatmap";
import { seqBins } from "../charts/palette";
import { STATUS_META } from "../Status";
import { SCHOOL_STATE, type SchoolState, schoolState } from "../../lib/schools";
import { BG_LAYER, blankStyle, firstSymbolLayer, loadBasemap, useBasemap } from "./basemap";

setWorkerUrl(workerUrl);

/*
 * O'zbekiston xaritasi — MapLibre GL JS (BSD-3, ochiq manbali WebGL xarita kutubxonasi).
 *
 * Tuzilishi (pastdan yuqoriga):
 *   1. Asos xarita — OpenFreeMap vektor tile'lari (ko'chalar, suvlar, aholi punktlari; ./basemap.ts).
 *      Internet bo'lmasa — fonsiz rejim: oddiy fon + respublika konturi.
 *   2. Viloyatlar / tumanlar — tanlangan ko'rsatkich bo'yicha rang (3D'da balandlik ham). Chegaralar
 *      admin panel bilan birga keladi (public/geo, OCHA COD-AB) — OSM chegaralariga bog'liq emas.
 *   3. Shahar va ko'cha nomlari (asos xaritadan) — rang qatlami ustida, o'qiladigan bo'lib qoladi.
 *   4. Maktablar (kompyuterlarining hozirgi holati), kompyuterlar (yaqinlashtirilganda), nomlar.
 *
 * Mavzu yoki asos xarita almashsa, MapLibre uslubni to'liq almashtiradi va o'z qatlamlarimiz o'chib
 * ketadi — shuning uchun "style.load" hodisasida ular qayta qo'shiladi (styleGen hisoblagichi), keyin
 * barcha ma'lumot effektlari (layersGen'ga bog'langan) ularni qayta to'ldiradi.
 *
 * Koordinatasi kiritilmagan maktab tuman markazi atrofida "taxminiy" (bo'sh doira) ko'rsatiladi.
 */

export interface MapFocus {
  level: Level;
  /** viloyat yoki tuman ID'si (bazadagi) */
  id?: number | string | null;
}

export type MapSelection =
  | { kind: "region"; id: string; name: string; value: number | null }
  | { kind: "district"; id: number; name: string; value: number | null }
  | { kind: "school"; school: GeoSchool; approx: boolean }
  | { kind: "device"; device: GeoDevice; school?: GeoSchool };

export interface MapLayers {
  districts: boolean;
  schools: boolean;
  devices: boolean;
}

export interface MapInfo {
  unmatched: GeoDistrict[];
  schools: number;
  approx: number;
  hidden: number;
}

export interface GeoMapProps {
  focus: MapFocus;
  metric: { id: string; label: string; unit: string };
  from: string;
  to: string;
  layers: MapLayers;
  mode: "2d" | "3d";
  className?: string;
  /** Sahifada (Tuzilma) — g'ildirak bilan sahifa aylanadi, xarita Ctrl + g'ildirak bilan */
  embedded?: boolean;
  selected?: MapSelection | null;
  onSelect?: (s: MapSelection | null) => void;
  /** Joylashuvni belgilash rejimi: xaritani bosish nuqtani tanlaydi */
  picking?: ((lng: number, lat: number) => void) | null;
  reloadKey?: number;
  onInfo?: (info: MapInfo) => void;
  /** Chap tomondagi panel kengligi (xaritani markazlashda hisobga olinadi) */
  padLeft?: number;
  /**
   * Maktablar ro'yxatini sahifa o'zi beradi (masalan, filtrlangan). Berilsa, xarita ularni o'zi
   * yuklamaydi; berilmasa (undefined) — fokus doirasidagi barcha maktablar serverdan olinadi.
   */
  schools?: GeoSchool[] | null;
}

type Colors = ReturnType<typeof readColors>;
function readColors() {
  const cs = getComputedStyle(document.documentElement);
  const v = (name: string) => cs.getPropertyValue(name).trim();
  return {
    seq5: [v("--seq-1"), v("--seq-3"), v("--seq-4"), v("--seq-5"), v("--seq-7")],
    bg: v("--surface-1"),
    land: v("--surface"),
    noData: v("--surface-2"),
    line: v("--outline-variant"),
    lineStrong: v("--outline"),
    ink: v("--on-surface"),
    primary: v("--primary"),
    good: v("--status-good"),
    warning: v("--status-warning"),
    critical: v("--status-critical"),
    off: v("--state-off"),
    inkVariant: v("--on-surface-variant"),
    theme: (document.documentElement.dataset.theme === "dark" ? "dark" : "light") as "light" | "dark",
  };
}

/** O'zimiz qo'shadigan manbalar (uslub almashganda qayta qo'shiladi) */
const SOURCES = ["country", "regions", "districts", "schools", "school-cols", "devices", "sel", "area-labels"] as const;
const EMPTY = { type: "FeatureCollection", features: [] } as const;

/** GeoJSON manbasini yangilash; uslub almashayotgan paytda manba bo'lmasa — jim o'tkazib yuboramiz */
function setData(map: MapLibre, id: (typeof SOURCES)[number], data: unknown) {
  (map.getSource(id) as GeoJSONSource | undefined)?.setData(data as never);
}
function setPaint(map: MapLibre, layer: string, prop: string, value: unknown) {
  if (map.getLayer(layer)) map.setPaintProperty(layer, prop as never, value as never);
}

/** Matnli qatlamlar uchun shriftlar (OpenFreeMap glyph serverida bor) */
const FONT = ["Noto Sans Regular"];
const FONT_BOLD = ["Noto Sans Bold"];

const UZ_BOUNDS: BBox = [55.9, 37.1, 73.2, 45.6];
const AREA_H = { region: 90_000, district: 28_000 }; // 3D balandligi (m), eng katta qiymat uchun


const shortName = (name: string) =>
  name
    .replace(/^Toshkent viloyati$/, "Toshkent vil.")
    .replace(/ viloyati$/, "")
    .replace(/ Respublikasi$/, " R.")
    .replace(/ tumani$/, "")
    .replace(/ shahri$/, " sh.");

const geomBox = (b: BBox): [[number, number], [number, number]] => [
  [b[0], b[1]],
  [b[2], b[3]],
];

interface Placed {
  school: GeoSchool;
  lng: number;
  lat: number;
  approx: boolean;
}

/** Maktab nuqtalari: haqiqiy koordinata yoki tuman markazi atrofida "kungaboqar" joylashuvi. */
function placeSchools(schools: GeoSchool[], toGeo: Map<number, string>, districts: Map<string, DistrictProps>): { placed: Placed[]; hidden: number } {
  const byDistrict = new Map<number, number>();
  const placed: Placed[] = [];
  let hidden = 0;
  for (const s of schools) {
    if (s.latitude !== null && s.longitude !== null) {
      placed.push({ school: s, lng: s.longitude, lat: s.latitude, approx: false });
      continue;
    }
    const g = toGeo.get(s.district_id);
    const d = g ? districts.get(g) : undefined;
    if (!d) {
      hidden++;
      continue;
    }
    const i = byDistrict.get(s.district_id) ?? 0;
    byDistrict.set(s.district_id, i + 1);
    const r = 0.006 * Math.sqrt(i + 0.5); // ~0.7 km qadam
    const a = i * 2.39996; // oltin burchak
    placed.push({ school: s, lng: d.lx + (r * Math.cos(a)) / Math.cos((d.ly * Math.PI) / 180), lat: d.ly + r * Math.sin(a), approx: true });
  }
  return { placed, hidden };
}

/** Kompyuterlar maktab nuqtasi atrofida (alohida koordinatasi yo'q). */
function deviceOffset(i: number, lat: number): [number, number] {
  const r = 0.00022 * Math.sqrt(i + 1);
  const a = i * 2.39996;
  return [(r * Math.cos(a)) / Math.cos((lat * Math.PI) / 180), r * Math.sin(a)];
}

function squareAround(lng: number, lat: number, half: number) {
  const dx = half / Math.cos((lat * Math.PI) / 180);
  return [
    [
      [lng - dx, lat - half],
      [lng + dx, lat - half],
      [lng + dx, lat + half],
      [lng - dx, lat + half],
      [lng - dx, lat - half],
    ],
  ];
}

interface Label {
  key: string;
  lng: number;
  lat: number;
  title: string;
  value?: string;
  prio: number;
  kind: "area" | "school";
}

/**
 * O'z manbalarimiz va qatlamlarimizni uslubga qo'shadi. Asos xarita bo'lsa, rang va chiziq qatlamlari
 * uning birinchi matnli qatlamidan OLDIN qo'yiladi — shahar/ko'cha nomlari ranglar ustida o'qiladi.
 * Maktablar, kompyuterlar va hudud nomlari — eng yuqorida.
 */
function installLayers(map: MapLibre, geo: GeoBoundaries, c: Colors, opts: { base: boolean; before?: string }) {
  const before = opts.base ? opts.before : undefined;
  map.addSource("country", { type: "geojson", data: geo.country as never });
  map.addSource("regions", { type: "geojson", data: geo.regions as never, promoteId: "id" });
  map.addSource("districts", { type: "geojson", data: geo.districts as never, promoteId: "id" });
  map.addSource("schools", { type: "geojson", data: EMPTY as never, promoteId: "sid" });
  map.addSource("school-cols", { type: "geojson", data: EMPTY as never });
  map.addSource("devices", { type: "geojson", data: EMPTY as never });
  map.addSource("sel", { type: "geojson", data: EMPTY as never });
  map.addSource("area-labels", { type: "geojson", data: EMPTY as never });

  const dim = ["boolean", ["feature-state", "out"], false] as ExpressionSpecification;
  const hover = ["boolean", ["feature-state", "hover"], false] as ExpressionSpecification;
  // Rang shaffofligi: asos xarita ustida — yaqinlashgan sari kamayadi (ko'chalar va binolar ko'rinsin)
  const opacity = (
    opts.base
      ? ["interpolate", ["linear"], ["zoom"], 5, ["case", dim, 0.25, hover, 0.92, 0.78], 10, ["case", dim, 0.15, hover, 0.7, 0.55], 13, ["case", dim, 0.04, 0.16]]
      : ["interpolate", ["linear"], ["zoom"], 10, ["case", dim, 0.35, hover, 1, 0.92], 14, ["case", dim, 0.12, 0.28]]
  ) as ExpressionSpecification;

  if (!opts.base) map.addLayer({ id: "country-fill", type: "fill", source: "country", paint: { "fill-color": c.land } });
  for (const src of ["regions", "districts"] as const) {
    map.addLayer({ id: `${src}-fill`, type: "fill", source: src, layout: { visibility: "none" }, paint: { "fill-color": c.noData, "fill-opacity": opacity } }, before);
    map.addLayer(
      {
        id: `${src}-ext`,
        type: "fill-extrusion",
        source: src,
        layout: { visibility: "none" },
        paint: {
          "fill-extrusion-color": c.noData,
          "fill-extrusion-height": ["coalesce", ["feature-state", "h"], 0] as ExpressionSpecification,
          "fill-extrusion-opacity": opts.base ? 0.85 : 0.92,
          "fill-extrusion-vertical-gradient": true,
        },
      },
      before,
    );
  }
  map.addLayer(
    {
      id: "districts-line",
      type: "line",
      source: "districts",
      layout: { visibility: "none" },
      paint: { "line-color": c.lineStrong, "line-width": ["interpolate", ["linear"], ["zoom"], 5, 0.3, 9, 1] as ExpressionSpecification, "line-opacity": 0.55 },
    },
    before,
  );
  map.addLayer(
    { id: "regions-line", type: "line", source: "regions", paint: { "line-color": c.lineStrong, "line-width": ["interpolate", ["linear"], ["zoom"], 5, 0.8, 9, 2] as ExpressionSpecification } },
    before,
  );
  map.addLayer({ id: "country-line", type: "line", source: "country", paint: { "line-color": c.ink, "line-width": 1.6, "line-opacity": 0.7 } }, before);
  map.addLayer({ id: "hl-line", type: "line", source: "districts", filter: ["==", ["get", "id"], ""], paint: { "line-color": c.ink, "line-width": 2.5 } }, before);
  map.addLayer(
    { id: "hl-region", type: "line", source: "regions", filter: ["==", ["get", "id"], ""], paint: { "line-color": c.ink, "line-width": 1.6, "line-opacity": 0.6 } },
    before,
  );
  // 3D maktab ustunlari (2D'da — doira, pastda)
  map.addLayer(
    {
      id: "school-cols",
      type: "fill-extrusion",
      source: "school-cols",
      layout: { visibility: "none" },
      paint: {
        "fill-extrusion-color": ["get", "color"] as ExpressionSpecification,
        "fill-extrusion-base": ["get", "base"] as ExpressionSpecification,
        "fill-extrusion-height": ["get", "h"] as ExpressionSpecification,
        "fill-extrusion-opacity": 1,
      },
    },
    before,
  );

  // ---- eng yuqori qatlamlar (asos xarita nomlari ustida)
  map.addLayer({
    id: "schools",
    type: "circle",
    source: "schools",
    layout: { visibility: "none" },
    paint: {
      "circle-radius": ["interpolate", ["linear"], ["zoom"], 5, ["+", 1.6, ["*", 0.12, ["sqrt", ["get", "n"]]]], 9, ["+", 4.5, ["*", 0.6, ["sqrt", ["get", "n"]]]], 14, ["+", 7, ["*", 1.2, ["sqrt", ["get", "n"]]]]] as ExpressionSpecification,
      "circle-color": ["get", "color"] as ExpressionSpecification,
      "circle-opacity": ["case", ["==", ["get", "ap"], 1], 0.15, 0.95] as ExpressionSpecification,
      "circle-stroke-color": ["case", ["==", ["get", "ap"], 1], ["get", "color"], c.land] as ExpressionSpecification,
      "circle-stroke-width": ["interpolate", ["linear"], ["zoom"], 5, 0.5, 10, 1.5] as ExpressionSpecification,
    },
  });
  map.addLayer({
    id: "devices",
    type: "circle",
    source: "devices",
    layout: { visibility: "none" },
    minzoom: 12,
    paint: {
      "circle-radius": ["interpolate", ["linear"], ["zoom"], 12, 2, 15, 5, 18, 9] as ExpressionSpecification,
      "circle-color": ["get", "color"] as ExpressionSpecification,
      "circle-stroke-color": ["case", ["==", ["get", "broken"], 1], c.critical, c.land] as ExpressionSpecification,
      "circle-stroke-width": ["case", ["==", ["get", "broken"], 1], 2, 1] as ExpressionSpecification,
    },
  });
  map.addLayer({
    id: "sel",
    type: "circle",
    source: "sel",
    paint: { "circle-radius": 14, "circle-color": "rgba(0,0,0,0)", "circle-stroke-color": c.primary, "circle-stroke-width": 3 },
  });

  // Matnlar — faqat asos xarita bilan (shriftlar uning serveridan). Fonsiz rejimda HTML nomlar ishlatiladi.
  if (!opts.base) return;
  map.addLayer({
    id: "school-labels",
    type: "symbol",
    source: "schools",
    minzoom: 12.5,
    layout: {
      visibility: "none",
      "text-field": ["get", "name"] as ExpressionSpecification,
      "text-font": FONT,
      "text-size": 11.5,
      "text-anchor": "top",
      "text-offset": [0, 1.1],
      "text-max-width": 10,
      "symbol-sort-key": ["-", 0, ["get", "n"]] as ExpressionSpecification, // kompyuteri ko'p maktab nomi birinchi
    },
    paint: { "text-color": c.inkVariant, "text-halo-color": c.land, "text-halo-width": 1.4 },
  });
  map.addLayer({
    id: "area-labels",
    type: "symbol",
    source: "area-labels",
    layout: {
      // Nom (kichikroq) va qiymat (qalin) — ikki qatorda
      "text-field": ["format", ["get", "t"], { "font-scale": 0.85 }, ["case", ["==", ["get", "v"], ""], "", ["concat", "\n", ["get", "v"]]], { "text-font": ["literal", FONT_BOLD] }] as ExpressionSpecification,
      "text-font": FONT,
      "text-size": 14,
      "text-line-height": 1.15,
      "text-max-width": 9,
      "text-padding": 3,
      "symbol-sort-key": ["get", "k"] as ExpressionSpecification, // katta hudud nomi birinchi joylashadi
    },
    paint: { "text-color": c.ink, "text-halo-color": c.land, "text-halo-width": 1.6 },
  });
}

export default function GeoMap(props: GeoMapProps) {
  const user = useUser();
  const { focus, metric, from, to, layers, mode, embedded, onSelect, picking, reloadKey = 0, onInfo, selected, padLeft = 0, schools: givenSchools } = props;
  const box = useRef<HTMLDivElement>(null);
  const labelsBox = useRef<HTMLDivElement>(null);
  const mapRef = useRef<MapLibre | null>(null);
  const [ready, setReady] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [geo, setGeo] = useState<GeoBoundaries | null>(null);
  const [dbDistricts, setDbDistricts] = useState<GeoDistrict[] | null>(null);
  const [fetchedSchools, setSchools] = useState<GeoSchool[] | null>(null);
  const ownSchools = givenSchools === undefined;
  const schools = ownSchools ? fetchedSchools : givenSchools;
  const [devices, setDevices] = useState<Map<number, GeoDevice[]>>(new Map());
  const [tip, setTip] = useState<{ x: number; y: number; body: ReactNode } | null>(null);
  const [zoom, setZoom] = useState(5);
  const [viewTick, setViewTick] = useState(0);
  const [boxWidth, setBoxWidth] = useState(0); // konteyner kengligi o'zgarsa — fokusga qayta moslaymiz
  const [colors, setColors] = useState<Colors>(readColors);
  const [basemap] = useBasemap();
  /** Hozir qo'llangan uslub: asos xarita bormi va rang qatlamlari qaysi qatlamdan oldin turadi */
  const styleRef = useRef<{ base: boolean; before?: string; loading: boolean }>({ base: false, loading: true });
  const [baseState, setBaseState] = useState<"ok" | "none" | "offline" | "loading">("loading");
  /** "style.load" hisoblagichi va o'z qatlamlarimiz qo'shilgan uslub raqami (teng bo'lsa — tayyor) */
  const [styleGen, setStyleGen] = useState(0);
  const [layersGen, setLayersGen] = useState(0);
  const useSymbols = baseState === "ok"; // matnlar MapLibre'da (shriftlar asos xarita serveridan); aks holda — HTML

  const areaLevel: "region" | "district" = layers.districts || focus.level !== "republic" ? "district" : "region";
  const focusScope = focus.level === "republic" ? {} : { level: focus.level, id: focus.id };

  // ---------------------------------------------------------------- ma'lumotlar
  useEffect(() => {
    loadBoundaries().then(setGeo, (e: Error) => setError(e.message));
  }, []);
  useEffect(() => {
    fetchGeoDistricts().then(setDbDistricts, (e: Error) => setError(e.message));
  }, [reloadKey]);
  const schoolScopeKey = JSON.stringify(focusScope);
  useEffect(() => {
    if (!ownSchools || (!layers.schools && !layers.devices)) return;
    let alive = true;
    fetchGeoSchools(JSON.parse(schoolScopeKey)).then(
      (r) => alive && setSchools(r.items),
      (e: Error) => alive && setError(e.message),
    );
    return () => {
      alive = false;
    };
  }, [schoolScopeKey, layers.schools, layers.devices, reloadKey, ownSchools]);

  const regionVals = useAnalytics({ metrics: [metric.id], dimensions: ["region"], from, to }, {}, reloadKey);
  // Tuman (yoki maktab) tanlanganda qiymatlar butun viloyat bo'yicha olinadi — qo'shnilar bilan taqqoslash uchun
  const focusDistrictId =
    focus.level === "district" ? Number(focus.id) : focus.level === "school" ? schools?.find((x) => String(x.id) === String(focus.id))?.district_id : undefined;
  const parentRegion = focusDistrictId !== undefined ? dbDistricts?.find((d) => d.id === focusDistrictId)?.region_id : undefined;
  // Tuman va maktab xodimi qo'shnilarni ko'ra olmaydi — unga o'z doirasi (bo'sh doira: server o'zi aniqlaydi)
  const ownOnly = user.level === "district" || user.level === "school";
  const inDistrict = focus.level === "district" || focus.level === "school";
  const valuesScope = ownOnly ? {} : inDistrict ? (parentRegion !== undefined ? { level: "region", id: parentRegion } : null) : focusScope;
  const districtVals = useAnalytics(areaLevel === "district" && valuesScope ? { metrics: [metric.id], dimensions: ["district"], from, to } : null, valuesScope ?? {}, reloadKey);

  const districtsById = useMemo(() => new Map((geo?.districts.features ?? []).map((f) => [f.properties.id, f.properties])), [geo]);
  const regionsById = useMemo(() => new Map((geo?.regions.features ?? []).map((f) => [f.properties.id, f.properties])), [geo]);
  const match = useMemo(() => (geo && dbDistricts ? matchDistricts(geo.districts, dbDistricts, geoIdFor) : null), [geo, dbDistricts]);

  /** Fokusdagi viloyat (xarita ID) — tuman fokusida ham uning viloyati */
  const focusRegionGeo = useMemo(() => {
    if (focus.level === "region") {
      const code = regionVals.data?.rows.find((r) => r.dims[0].key === String(focus.id))?.dims[0].meta;
      const fromDistricts = dbDistricts?.find((d) => String(d.region_id) === String(focus.id))?.region_code;
      return geoIdFor(code ?? fromDistricts);
    }
    if (focusDistrictId !== undefined && match) {
      const g = match.toGeo.get(focusDistrictId);
      return g ? districtsById.get(g)?.region : undefined;
    }
    return undefined;
  }, [focus.level, focus.id, regionVals.data, dbDistricts, match, districtsById, focusDistrictId]);
  const focusDistrictGeo = focusDistrictId !== undefined && match ? match.toGeo.get(focusDistrictId) : undefined;

  /** Hudud qiymatlari: xarita ID -> qiymat */
  const areaValues = useMemo(() => {
    const m = new Map<string, { value: number | null; dbId: string; name: string }>();
    if (areaLevel === "region") {
      regionVals.data?.rows.forEach((r) => {
        const g = geoIdFor(r.dims[0].meta);
        if (g) m.set(g, { value: r.values[0], dbId: r.dims[0].key, name: r.dims[0].label });
      });
    } else if (match) {
      districtVals.data?.rows.forEach((r) => {
        const g = match.toGeo.get(Number(r.dims[0].key));
        if (g) m.set(g, { value: r.values[0], dbId: r.dims[0].key, name: r.dims[0].label });
      });
    }
    return m;
  }, [areaLevel, regionVals.data, districtVals.data, match]);

  /** Rang shkalasi faqat ko'rinadigan (fokusdagi) hududlar bo'yicha */
  const inFocus = useMemo(() => {
    return (geoId: string) => {
      if (areaLevel === "region") return true;
      const d = districtsById.get(geoId);
      if (!d) return false;
      if (focusDistrictGeo) return geoId === focusDistrictGeo;
      if (focusRegionGeo) return d.region === focusRegionGeo;
      return true;
    };
  }, [areaLevel, districtsById, focusDistrictGeo, focusRegionGeo]);

  const scale = useMemo(() => {
    const vals = [...areaValues.entries()].filter(([g, v]) => v.value !== null && (focusDistrictGeo ? districtsById.get(g)?.region === districtsById.get(focusDistrictGeo)?.region : inFocus(g))).map(([, v]) => v.value!);
    const min = Math.min(...vals, metric.unit === "percent" ? Infinity : 0);
    const max = Math.max(...vals, 0);
    return { min: Number.isFinite(min) ? min : 0, max, has: vals.length > 0 };
  }, [areaValues, inFocus, focusDistrictGeo, districtsById, metric.unit]);

  /** 3D balandlik (m): hudud qiymatiga mutanosib; fokusdan tashqaridagilar — past */
  const areaHeights = useMemo(() => {
    const m = new Map<string, number>();
    const span = scale.max - scale.min || 1;
    for (const [id, v] of areaValues) {
      if (v.value === null || !inFocus(id)) continue;
      m.set(id, 1500 + ((v.value - scale.min) / span) * AREA_H[areaLevel]);
    }
    return m;
  }, [areaValues, scale, inFocus, areaLevel]);

  const placed = useMemo(() => (schools && match && geo ? placeSchools(schools, match.toGeo, districtsById) : null), [schools, match, geo, districtsById]);
  const schoolById = useMemo(() => new Map((placed?.placed ?? []).map((p) => [p.school.id, p])), [placed]);

  useEffect(() => {
    if (!onInfo || !match) return;
    onInfo({ unmatched: match.unmatched, schools: placed?.placed.length ?? 0, approx: placed?.placed.filter((p) => p.approx).length ?? 0, hidden: placed?.hidden ?? 0 });
  }, [onInfo, match, placed]);

  // ---------------------------------------------------------------- xarita yaratish
  useEffect(() => {
    if (!box.current) return;
    const map = new MapLibre({
      container: box.current,
      style: blankStyle(readColors().bg), // asos xarita keyin (pastdagi effekt) yuklanadi
      bounds: geomBox(UZ_BOUNDS),
      fitBoundsOptions: { padding: 24 },
      // keng chegara: tor/baland ekranda (telefon) ham butun respublika sig'adigan masshtab bo'lsin
      maxBounds: [
        [25, 12],
        [105, 62],
      ],
      minZoom: 3, // tor ekranda (telefon) ham butun respublika sig'sin
      maxZoom: 18,
      maxPitch: 70,
      attributionControl: false,
      cooperativeGestures: embedded,
      dragRotate: true,
      locale: {
        "NavigationControl.ZoomIn": "Yaqinlashtirish",
        "NavigationControl.ZoomOut": "Uzoqlashtirish",
        "NavigationControl.ResetBearing": "Shimolga qaytarish (bosib suring — burish)",
        "FullscreenControl.Enter": "To'liq ekran",
        "FullscreenControl.Exit": "To'liq ekrandan chiqish",
        "AttributionControl.ToggleAttribution": "Manba",
        "CooperativeGesturesHandler.WindowsHelpText": "Xaritani kattalashtirish: Ctrl + g'ildirak",
        "CooperativeGesturesHandler.MacHelpText": "Xaritani kattalashtirish: ⌘ + g'ildirak",
        "CooperativeGesturesHandler.MobileHelpText": "Xaritani surish uchun ikki barmoq bilan",
        "ScaleControl.Kilometers": "km",
        "ScaleControl.Meters": "m",
      },
    });
    map.addControl(new NavigationControl({ visualizePitch: true }), "top-right");
    map.addControl(new FullscreenControl({ container: box.current.parentElement ?? undefined }), "top-right");
    map.addControl(new ScaleControl({ unit: "metric" }), "bottom-right");
    // Manbalar: chegaralar (OCHA) + asos xarita manbalari (OpenFreeMap / OpenMapTiles / OSM — uslubdan avtomatik)
    map.addControl(new AttributionControl({ compact: true, customAttribution: UZ_ATTRIBUTION }), "bottom-right");
    map.on("load", () => setReady(true));
    map.on("style.load", () => {
      styleRef.current.loading = false;
      setStyleGen((g) => g + 1);
    });
    // Ba'zi uslublarda (masalan, "fiord") belgi rasmi yetishmaydi — bo'sh rasm qo'yamiz, ogohlantirish chiqmasin
    map.on("styleimagemissing", (e) => {
      if (!map.hasImage(e.id)) map.addImage(e.id, { width: 1, height: 1, data: new Uint8Array(4) });
    });
    map.on("moveend", () => {
      const z = map.getZoom();
      setZoom(z);
      if (z >= 12.5) setViewTick((t) => t + 1);
    });
    mapRef.current = map;
    if (import.meta.env.DEV) (window as unknown as { __geomap?: MapLibre }).__geomap = map; // brauzer konsolida tekshirish uchun
    const ro = new ResizeObserver((entries) => {
      map.resize();
      setBoxWidth(Math.round(entries[0].contentRect.width / 40) * 40);
    });
    ro.observe(box.current);
    // Mavzu almashsa — ranglarni qayta o'qiymiz
    const mo = new MutationObserver(() => setColors(readColors()));
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      ro.disconnect();
      mo.disconnect();
      map.remove();
      mapRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // ---------------------------------------------------------------- asos xarita (OpenFreeMap)
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !ready) return;
    let alive = true;
    const apply = (style: StyleSpecification | null, state: "ok" | "none" | "offline") => {
      if (!alive) return;
      const base = style !== null;
      // Fonsiz → fonsiz: uslubni qayta yuklash shart emas (masalan, birinchi ochilishda)
      if (!base && !styleRef.current.base && map.getLayer(BG_LAYER)) {
        setBaseState(state);
        return;
      }
      styleRef.current = { base, before: firstSymbolLayer(style), loading: true };
      setLayersGen(0);
      setBaseState(state);
      map.setStyle(style ?? blankStyle(readColors().bg), { diff: false });
    };
    setBaseState(basemap === "none" ? "none" : "loading");
    loadBasemap(basemap, colors.theme).then(
      (style) => apply(style, style ? "ok" : "none"),
      () => apply(null, "offline"), // tile serveri ochilmadi — fonsiz davom etamiz
    );
    return () => {
      alive = false;
    };
  }, [ready, basemap, colors.theme]);

  // O'z qatlamlarimiz — har yangi uslub yuklanganda (styleGen) qayta qo'shiladi
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !geo || !styleGen || styleRef.current.loading || map.getSource("regions")) return;
    installLayers(map, geo, readColors(), styleRef.current);
    setLayersGen(styleGen);
  }, [styleGen, geo]);
  const layersReady = layersGen > 0;

  // ---------------------------------------------------------------- ranglar va qiymatlar
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady) return;
    // Uslub almashayotgan payt (setStyle chaqirilgan, qatlamlar hali qayta qo'shilmagan) — kutamiz
    if (!map.getSource("regions") || !map.getSource("districts")) return;
    const c = colors;
    if (!styleRef.current.base) {
      setPaint(map, BG_LAYER, "background-color", c.bg);
      setPaint(map, "country-fill", "fill-color", c.land);
    }
    setPaint(map, "country-line", "line-color", c.ink);
    setPaint(map, "regions-line", "line-color", c.lineStrong);
    setPaint(map, "districts-line", "line-color", c.lineStrong);
    setPaint(map, "hl-line", "line-color", c.ink);
    setPaint(map, "hl-region", "line-color", c.ink);
    setPaint(map, "sel", "circle-stroke-color", c.primary);
    for (const l of ["area-labels", "school-labels"]) {
      setPaint(map, l, "text-color", l === "area-labels" ? c.ink : c.inkVariant);
      setPaint(map, l, "text-halo-color", c.land);
    }

    const { edges } = seqBins(scale.min, scale.max);
    const color = [
      "case",
      ["==", ["typeof", ["feature-state", "v"]], "number"],
      ["step", ["feature-state", "v"], c.seq5[0], edges[1], c.seq5[1], edges[2], c.seq5[2], edges[3], c.seq5[3], edges[4], c.seq5[4]],
      c.noData,
    ] as ExpressionSpecification;
    for (const src of ["regions", "districts"] as const) {
      setPaint(map, `${src}-fill`, "fill-color", color);
      setPaint(map, `${src}-ext`, "fill-extrusion-color", color);
      map.removeFeatureState({ source: src });
    }
    const src = areaLevel === "region" ? "regions" : "districts";
    const feats = areaLevel === "region" ? geo!.regions.features : geo!.districts.features;
    for (const f of feats) {
      const id = f.properties.id;
      const v = areaValues.get(id)?.value ?? null;
      map.setFeatureState({ source: src, id }, { v: v ?? undefined, out: !inFocus(id), h: areaHeights.get(id) ?? 300 });
    }
  }, [layersGen, colors, areaValues, scale, areaLevel, inFocus, geo, areaHeights]);

  // Qatlamlar ko'rinishi va 2D/3D
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady) return;
    const vis = (id: string, on: boolean) => map.getLayer(id) && map.setLayoutProperty(id, "visibility", on ? "visible" : "none");
    const is3d = mode === "3d";
    vis("regions-fill", areaLevel === "region" && !is3d);
    vis("regions-ext", areaLevel === "region" && is3d);
    vis("districts-fill", areaLevel === "district" && !is3d);
    vis("districts-ext", areaLevel === "district" && is3d);
    vis("districts-line", areaLevel === "district" || zoom >= 7);
    vis("schools", layers.schools && !is3d);
    vis("school-labels", layers.schools);
    vis("school-cols", layers.schools && is3d);
    vis("devices", layers.devices);
  }, [layersGen, mode, areaLevel, layers.schools, layers.devices, zoom]);

  // 2D <-> 3D: faqat rejim o'zgarganda kamerani egamiz (boshqa animatsiyalarni to'xtatib qo'ymaslik uchun)
  const prevMode = useRef(mode);
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady || prevMode.current === mode) return;
    prevMode.current = mode;
    map.easeTo({ pitch: mode === "3d" ? 55 : 0, bearing: mode === "3d" ? -12 : 0, duration: 700 });
  }, [layersReady, mode]);

  // Maktablar va kompyuterlar manbalari
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady || !placed) return;
    const c = colors;
    const colorOf: Record<SchoolState, string> = { good: c.good, warning: c.warning, critical: c.critical, none: c.off };
    const pts = placed.placed.map((p) => ({
      type: "Feature",
      properties: { sid: p.school.id, name: p.school.name, n: p.school.devices, ap: p.approx ? 1 : 0, color: colorOf[schoolState(p.school)] },
      geometry: { type: "Point", coordinates: [p.lng, p.lat] },
    }));
    setData(map, "schools", { type: "FeatureCollection", features: pts });
    // 3D: maktab ustuni o'z hududi "platosi" ustidan boshlanadi (aks holda baland hudud ichida yo'qoladi)
    const baseOf = (p: Placed) => {
      const g = match?.toGeo.get(p.school.district_id);
      const id = g && areaLevel === "region" ? districtsById.get(g)?.region : g;
      return (id && areaHeights.get(id)) || 300;
    };
    const cols = placed.placed.map((p) => {
      const base = baseOf(p);
      return {
        type: "Feature",
        properties: { sid: p.school.id, base, h: base + 600 + p.school.devices * 260, color: colorOf[schoolState(p.school)] },
        geometry: { type: "Polygon", coordinates: squareAround(p.lng, p.lat, 0.003) },
      };
    });
    setData(map, "school-cols", { type: "FeatureCollection", features: cols });
  }, [layersGen, placed, colors, areaHeights, areaLevel, match, districtsById]);

  // Kompyuterlar: yaqinlashtirilganda ko'rinadigan maktablar uchun yuklanadi
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady || !layers.devices || !placed) return;
    let timer = 0;
    const load = () => {
      if (map.getZoom() < 12) return;
      const b = map.getBounds();
      const want = placed.placed.filter((p) => p.school.devices > 0 && b.contains([p.lng, p.lat]) && !devices.has(p.school.id)).slice(0, 300);
      if (!want.length) return;
      fetchGeoDevices(want.map((p) => p.school.id)).then((items) => {
        setDevices((prev) => {
          const next = new Map(prev);
          want.forEach((p) => next.set(p.school.id, []));
          items.forEach((d) => next.get(d.school_id)?.push(d));
          return next;
        });
      }, () => {});
    };
    const onMove = () => {
      clearTimeout(timer);
      timer = window.setTimeout(load, 250);
    };
    load();
    map.on("moveend", onMove);
    return () => {
      clearTimeout(timer);
      map.off("moveend", onMove);
    };
  }, [layersReady, layers.devices, placed, devices]);
  useEffect(() => setDevices(new Map()), [reloadKey]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady) return;
    const c = colors;
    const colorOf = { online: c.good, no_connection: c.warning, offline: c.off } as const;
    const feats: unknown[] = [];
    devices.forEach((list, sid) => {
      const p = schoolById.get(sid);
      if (!p) return;
      list.forEach((d, i) => {
        const [dx, dy] = deviceOffset(i, p.lat);
        feats.push({
          type: "Feature",
          properties: { id: d.id, sid, color: colorOf[d.status], broken: d.condition === "broken" ? 1 : 0 },
          geometry: { type: "Point", coordinates: [p.lng + dx, p.lat + dy] },
        });
      });
    });
    setData(map, "devices", { type: "FeatureCollection", features: feats });
  }, [layersGen, devices, schoolById, colors]);

  // Tanlangan maktab halqasi
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady) return;
    const sid = selected?.kind === "school" ? selected.school.id : selected?.kind === "device" ? selected.device.school_id : null;
    const p = sid !== null ? schoolById.get(sid) : undefined;
    setData(map, "sel", {
      type: "FeatureCollection",
      features: p ? [{ type: "Feature", properties: {}, geometry: { type: "Point", coordinates: [p.lng, p.lat] } }] : [],
    });
    if (!map.getLayer("hl-line") || !map.getLayer("hl-region")) return;
    map.setFilter("hl-line", ["==", ["get", "id"], selected?.kind === "district" ? (match?.toGeo.get(selected.id) ?? "") : (focusDistrictGeo ?? "")]);
    map.setFilter("hl-region", ["==", ["get", "id"], focusRegionGeo ?? ""]);
  }, [layersGen, selected, schoolById, match, focusDistrictGeo, focusRegionGeo]);

  // Maktab tanlansa — unga yaqinlashamiz (kompyuterlari ko'rinadigan darajagacha)
  const selSchool = selected?.kind === "school" ? selected.school.id : null;
  const flewToSchool = useRef(false);
  useEffect(() => {
    const map = mapRef.current;
    const p = selSchool !== null ? schoolById.get(selSchool) : undefined;
    if (!map || !p) return;
    flewToSchool.current = true;
    map.flyTo({ center: [p.lng, p.lat], zoom: Math.max(map.getZoom(), 14.5), duration: 900 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selSchool]);

  // Tuman tanlansa (fokus o'zgarmasa ham) — uning chegarasiga yaqinlashamiz
  const selDistrictGeo = selected?.kind === "district" ? match?.toGeo.get(selected.id) : undefined;
  useEffect(() => {
    const map = mapRef.current;
    const b = selDistrictGeo ? districtsById.get(selDistrictGeo)?.bbox : undefined;
    if (!map || !layersReady || !b) return;
    const small = (box.current?.clientWidth ?? 1000) < 700;
    map.fitBounds(geomBox(b), { padding: small ? 24 : 60, maxZoom: 11, duration: 900 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [layersReady, selDistrictGeo]);

  // ---------------------------------------------------------------- fokusga uchish
  const focusKey = `${focus.level}:${focus.id ?? ""}:${focusRegionGeo ?? ""}:${focusDistrictGeo ?? ""}`;
  const fittedKey = useRef("");
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersReady) return;
    // Faqat fokus, panel yoki o'lcham o'zgarganda; mavzu/fon almashishi kamerani qayta joylamaydi
    const key = `${focusKey}|${padLeft}|${schoolById.size > 0}|${boxWidth}`;
    if (fittedKey.current === key) return;
    fittedKey.current = key;
    // Havola orqali maktab tanlangan holda ochilganda (bir marta) — fokus hududiga emas, o'sha maktabga
    const sel = selSchool !== null && !flewToSchool.current ? schoolById.get(selSchool) : undefined;
    if (sel) {
      flewToSchool.current = true;
      map.flyTo({ center: [sel.lng, sel.lat], zoom: Math.max(map.getZoom(), 14.5), duration: 900 });
      return;
    }
    let b: BBox = UZ_BOUNDS;
    if (focus.level === "district" && focusDistrictGeo) b = districtsById.get(focusDistrictGeo)?.bbox ?? b;
    else if ((focus.level === "region" || focus.level === "district") && focusRegionGeo) b = regionsById.get(focusRegionGeo)?.bbox ?? b;
    else if (focus.level === "school") {
      const p = schoolById.get(Number(focus.id));
      if (p) {
        map.flyTo({ center: [p.lng, p.lat], zoom: 15, duration: 900 });
        return;
      }
    }
    const small = (box.current?.clientWidth ?? 1000) < 700;
    map.fitBounds(geomBox(b), {
      padding: { top: 40, bottom: 40, left: small ? 20 : 40 + padLeft, right: small ? 20 : 60 },
      pitch: mode === "3d" ? 55 : 0,
      bearing: mode === "3d" ? -12 : 0,
      duration: 900,
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [layersReady, focusKey, padLeft, schoolById.size > 0, boxWidth]);

  // ---------------------------------------------------------------- sichqoncha: tooltip, hover, bosish
  const handlers = useRef({ onSelect, picking, areaValues, areaLevel, schoolById, devices, metric });
  handlers.current = { onSelect, picking, areaValues, areaLevel, schoolById, devices, metric };

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !ready) return;
    let hovered: { source: string; id: string } | null = null;
    const pick = (e: MapMouseEvent): MapGeoJSONFeature | undefined => {
      const h = handlers.current;
      const ids = ["devices", "schools", "school-cols", h.areaLevel === "region" ? "regions-fill" : "districts-fill", h.areaLevel === "region" ? "regions-ext" : "districts-ext"].filter(
        (l) => map.getLayer(l) && map.getLayoutProperty(l, "visibility") !== "none",
      );
      if (!ids.length) return undefined;
      return map.queryRenderedFeatures(e.point, { layers: ids })[0];
    };
    const setHover = (f?: MapGeoJSONFeature) => {
      const next = f && (f.source === "regions" || f.source === "districts") ? { source: f.source, id: String(f.id) } : null;
      if (hovered && (!next || hovered.id !== next.id) && map.getSource(hovered.source)) map.setFeatureState(hovered, { hover: false });
      if (next) map.setFeatureState(next, { hover: true });
      hovered = next;
    };
    const describe = (f: MapGeoJSONFeature): ReactNode => {
      const h = handlers.current;
      if (f.source === "devices") {
        const list = h.devices.get(Number(f.properties.sid)) ?? [];
        const d = list.find((x) => x.id === f.properties.id);
        if (!d) return null;
        return (
          <>
            <b>{d.hostname}</b>
            <span>
              <i className="sw" style={{ background: STATUS_META[d.status].color }} /> {STATUS_META[d.status].label}
              {d.condition === "broken" ? " · nosoz" : ""}
            </span>
          </>
        );
      }
      if (f.source === "schools" || f.source === "school-cols") {
        const p = h.schoolById.get(Number(f.properties.sid));
        if (!p) return null;
        const s = p.school;
        return (
          <>
            <b>{s.name}</b>
            <span>
              {fmtNumber(s.devices)} ta kompyuter · {fmtNumber(s.online)} onlayn
              {s.no_connection ? ` · ${fmtNumber(s.no_connection)} aloqa yo'q` : ""}
            </span>
            {p.approx && <span className="muted">Joylashuv kiritilmagan — taxminiy (tuman markazi)</span>}
          </>
        );
      }
      const props = f.properties as RegionProps | DistrictProps;
      const v = h.areaValues.get(props.id);
      return (
        <>
          <b>{v?.name ?? props.name}</b>
          <span>
            {h.metric.label}: <b>{v?.value === null || v === undefined ? "ma'lumot yo'q" : fmtUnit(v.value, h.metric.unit)}</b>
          </span>
          {!v && f.source === "districts" && <span className="muted">Bu tuman bazada yo'q yoki nomi mos kelmadi</span>}
        </>
      );
    };
    const onMove = (e: MapMouseEvent) => {
      if (handlers.current.picking) {
        map.getCanvas().style.cursor = "crosshair";
        setTip(null);
        return;
      }
      const f = pick(e);
      setHover(f);
      map.getCanvas().style.cursor = f ? "pointer" : "";
      const body = f ? describe(f) : null;
      setTip(body ? { x: e.point.x, y: e.point.y, body } : null);
    };
    const onLeave = () => {
      setHover(undefined);
      setTip(null);
    };
    const onClick = (e: MapMouseEvent) => {
      const h = handlers.current;
      if (h.picking) {
        h.picking(e.lngLat.lng, e.lngLat.lat);
        return;
      }
      const f = pick(e);
      if (!h.onSelect) return;
      if (!f) return h.onSelect(null);
      if (f.source === "devices") {
        const sid = Number(f.properties.sid);
        const d = h.devices.get(sid)?.find((x) => x.id === f.properties.id);
        if (d) h.onSelect({ kind: "device", device: d, school: h.schoolById.get(sid)?.school });
        return;
      }
      if (f.source === "schools" || f.source === "school-cols") {
        const p = h.schoolById.get(Number(f.properties.sid));
        if (p) h.onSelect({ kind: "school", school: p.school, approx: p.approx });
        return;
      }
      const v = h.areaValues.get(String(f.id));
      if (!v) return;
      if (f.source === "regions") h.onSelect({ kind: "region", id: v.dbId, name: v.name, value: v.value });
      else h.onSelect({ kind: "district", id: Number(v.dbId), name: v.name, value: v.value });
    };
    map.on("mousemove", onMove);
    map.on("mouseout", onLeave);
    map.on("click", onClick);
    return () => {
      map.off("mousemove", onMove);
      map.off("mouseout", onLeave);
      map.off("click", onClick);
    };
  }, [ready]);

  useEffect(() => {
    const map = mapRef.current;
    if (map) map.getCanvas().style.cursor = picking ? "crosshair" : "";
  }, [picking]);

  // ---------------------------------------------------------------- nomlar (bir-birini bosmaydi)
  /** Hudud nomlari va qiymatlari */
  const areaLabels = useMemo<Label[]>(() => {
    if (!geo) return [];
    const out: Label[] = [];
    if (areaLevel === "region") {
      for (const f of geo.regions.features) {
        const p = f.properties;
        const v = areaValues.get(p.id);
        const area = (p.bbox[2] - p.bbox[0]) * (p.bbox[3] - p.bbox[1]);
        out.push({ key: "r" + p.id, lng: p.lx, lat: p.ly, title: shortName(v?.name ?? p.name), value: v?.value != null ? fmtUnit(v.value, metric.unit) : undefined, prio: area, kind: "area" });
      }
    } else {
      for (const f of geo.districts.features) {
        const p = f.properties;
        if (!inFocus(p.id) && !(focusRegionGeo && p.region === focusRegionGeo)) continue;
        if (!focusRegionGeo && !focusDistrictGeo && zoom < 7) continue; // respublika bo'yicha 199 ta nom — faqat yaqinlashtirilganda
        const v = areaValues.get(p.id);
        const area = (p.bbox[2] - p.bbox[0]) * (p.bbox[3] - p.bbox[1]);
        out.push({ key: "d" + p.id, lng: p.lx, lat: p.ly, title: shortName(v?.name ?? p.name), value: v?.value != null ? fmtUnit(v.value, metric.unit) : undefined, prio: area, kind: "area" });
      }
    }
    return out.sort((a, b) => b.prio - a.prio);
  }, [geo, areaLevel, areaValues, metric.unit, inFocus, focusRegionGeo, focusDistrictGeo, zoom]);

  // MapLibre matn qatlami uchun — to'qnashuvni (bir-birini bosishni) MapLibre o'zi hal qiladi
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !layersGen) return;
    setData(map, "area-labels", {
      type: "FeatureCollection",
      features: areaLabels.map((l, i) => ({
        type: "Feature",
        properties: { t: l.title, v: l.value ?? "", k: i },
        geometry: { type: "Point", coordinates: [l.lng, l.lat] },
      })),
    });
  }, [layersGen, areaLabels]);

  /** HTML nomlar (fonsiz rejim — shriftlar serveri yo'q): hududlar + yaqinda maktablar */
  const labels = useMemo<Label[]>(() => {
    if (useSymbols) return [];
    const out = [...areaLabels];
    const map = mapRef.current;
    if (zoom >= 12.5 && placed && map) {
      const b = map.getBounds();
      let n = 0;
      for (const p of placed.placed) {
        if (n >= 150 || !b.contains([p.lng, p.lat])) continue;
        out.push({ key: "s" + p.school.id, lng: p.lng, lat: p.lat, title: p.school.name, prio: 1e6 + p.school.devices, kind: "school" });
        n++;
      }
    }
    return out.sort((a, b) => b.prio - a.prio);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [useSymbols, areaLabels, zoom, placed, viewTick]);

  useEffect(() => {
    const map = mapRef.current;
    const host = labelsBox.current;
    if (!host) return;
    host.replaceChildren();
    if (!map || !layersReady || !labels.length) return;
    const els = labels.map((l) => {
      const el = document.createElement("div");
      el.className = `mlabel mlabel--${l.kind}`;
      const t = document.createElement("span");
      t.textContent = l.title;
      el.appendChild(t);
      if (l.value) {
        const v = document.createElement("b");
        v.textContent = l.value;
        el.appendChild(v);
      }
      host.appendChild(el);
      return el;
    });
    const sizes = els.map((el) => [el.offsetWidth, el.offsetHeight]);
    let frame = 0;
    const place = () => {
      frame = 0;
      const W = host.clientWidth;
      const H = host.clientHeight;
      const taken: [number, number, number, number][] = [];
      let shown = 0;
      labels.forEach((l, i) => {
        const el = els[i];
        const p = map.project([l.lng, l.lat]);
        const [w, h] = sizes[i];
        const x = p.x - w / 2;
        const y = l.kind === "school" ? p.y + 22 : p.y - h / 2;
        const r: [number, number, number, number] = [x - 2, y - 2, x + w + 2, y + h + 2];
        const visible = shown < 120 && x > -w && y > -h && x < W && y < H && !taken.some((t) => r[0] < t[2] && r[2] > t[0] && r[1] < t[3] && r[3] > t[1]);
        if (visible) {
          taken.push(r);
          shown++;
          el.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
          el.style.visibility = "visible";
        } else el.style.visibility = "hidden";
      });
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(place);
    };
    place();
    map.on("move", schedule);
    map.on("resize", schedule);
    return () => {
      cancelAnimationFrame(frame);
      map.off("move", schedule);
      map.off("resize", schedule);
    };
  }, [layersReady, labels]);

  const loading = !layersReady || regionVals.loading || districtVals.loading;
  const fmt = (v: number) => fmtUnit(v, metric.unit);

  return (
    <div className={["geomap", props.className].filter(Boolean).join(" ")}>
      <div ref={box} className="geomap__canvas" />
      <div ref={labelsBox} className="geomap__labels" aria-hidden="true" />
      {tip && (
        <div className="geomap__tip" style={{ left: tip.x, top: tip.y }}>
          {tip.body}
        </div>
      )}
      {loading && !error && <div className="geomap__busy" role="status">Yuklanmoqda…</div>}
      {error && <div className="geomap__error">{error}</div>}
      <div className="geomap__legend">
        <div className="geomap__legend-title">
          {metric.label} · {areaLevel === "region" ? "viloyatlar" : "tumanlar"}
        </div>
        {scale.has ? <SeqLegend min={scale.min} max={scale.max} format={fmt} /> : <span className="muted small">Bu davrda ma'lumot yo'q</span>}
        {layers.schools && (
          <div className="geomap__legend-items">
            <span className="muted small">Maktablar (kompyuterlar holati):</span>
            {(Object.keys(SCHOOL_STATE) as SchoolState[]).map((k) => (
              <span key={k}>
                <i className="dot" style={{ background: SCHOOL_STATE[k].color }} />
                {SCHOOL_STATE[k].label}
              </span>
            ))}
            <span>
              <i className="dot dot--hollow" /> Taxminiy joylashuv
            </span>
          </div>
        )}
        {baseState === "offline" && <div className="muted small geomap__legend-note">Fon xaritasi yuklanmadi (internet yo'q) — faqat chegaralar</div>}
        {layers.devices && (
          <div className="geomap__legend-items">
            <span className="muted small">Kompyuterlar {zoom < 12 ? "(yaqinlashtiring)" : ""}:</span>
            {(["online", "no_connection", "offline"] as const).map((k) => (
              <span key={k}>
                <i className="dot" style={{ background: STATUS_META[k].color }} />
                {STATUS_META[k].label}
              </span>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

/** Tanlangan hudud yoki maktab uchun "onlayn ulush" qisqa matni. */
export const onlineShare = (s: GeoSchool) => (s.devices ? fmtPercent((s.online / s.devices) * 100) : "—");
