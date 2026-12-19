import type { ExpressionSpecification, LayerSpecification, StyleSpecification } from "maplibre-gl";
import { useCallback, useEffect, useState } from "react";

/*
 * Asos xarita (fon) — OpenFreeMap vektor tile'lari.
 *
 * OpenFreeMap (https://openfreemap.org) — OpenStreetMap ma'lumotlari asosidagi bepul vektor xarita:
 * API kalit, ro'yxatdan o'tish va so'rovlar limiti yo'q. Tile'lar OpenMapTiles sxemasida, shuning uchun
 * MapLibre GL to'g'ridan-to'g'ri o'qiydi. Ko'chalar, daryolar, aholi punktlari, binolar — hammasi shu yerdan.
 *
 * Ustiga biz o'z qatlamlarimizni qo'yamiz: viloyat/tuman chegaralari (OCHA COD-AB), ko'rsatkich ranglari,
 * maktablar va kompyuterlar. Tile serveriga ulanib bo'lmasa (ichki tarmoq, internet yo'q) xarita
 * fonsiz rejimga o'tadi — chegaralar va ma'lumotlar baribir ko'rinadi.
 *
 * O'z serveringizda tile'larni saqlamoqchi bo'lsangiz (OpenFreeMap ochiq manbali, o'rnatsa bo'ladi):
 *   web/.env.production → VITE_BASEMAP_URL=https://tiles.sizning-domen.uz/styles
 */

/** Foydalanuvchi tanlovi: oddiy (och, kam detal) / batafsil (ko'chalar, binolar) / fonsiz */
export type BasemapKind = "simple" | "detailed" | "none";

export const BASEMAP_OPTIONS: { key: BasemapKind; label: string; title: string }[] = [
  { key: "simple", label: "Oddiy", title: "Och fon: shaharlar, yo'llar, suvlar — ma'lumot ranglari aniq ko'rinadi" },
  { key: "detailed", label: "Batafsil", title: "Ko'chalar, binolar, bog'lar — maktab joylashuvini topish uchun qulay" },
  { key: "none", label: "Fonsiz", title: "Faqat chegaralar — internetsiz ham ishlaydi" },
];

const BASE_URL = String(import.meta.env.VITE_BASEMAP_URL ?? "https://tiles.openfreemap.org/styles").replace(/\/+$/, "");

/** Mavzuga qarab OpenFreeMap uslubi: yorug' mavzuda och xarita, qorong'ida — to'q */
const STYLE_NAMES: Record<Exclude<BasemapKind, "none">, Record<"light" | "dark", string>> = {
  simple: { light: "positron", dark: "dark" },
  detailed: { light: "liberty", dark: "fiord" },
};

/** Fonsiz rejimda va tile yuklanmaganda shu qatlam bilan boshlanadi */
export const BG_LAYER = "bg";

export function blankStyle(bg: string): StyleSpecification {
  return { version: 8, sources: {}, layers: [{ id: BG_LAYER, type: "background", paint: { "background-color": bg } }] };
}

// ---------------------------------------------------------------- nomlarni o'zbekchalashtirish

/**
 * Joy nomi: avval lotin yozuvidagi nom. O'zbekistonda OSM'dagi asosiy nom o'zbekcha lotincha
 * ("Toshkent", "Kattaqo'rg'on"); qo'shni davlatlarda kirill nomining lotincha transliteratsiyasi.
 * (OpenFreeMap uslublari standart holatda inglizcha nomni ko'rsatadi: "Tashkent".)
 */
const NAME: ExpressionSpecification = ["coalesce", ["get", "name:latin"], ["get", "name"]];

/** Qo'shni davlatlar nomi o'zbekcha (tile'larda o'zbekcha tarjima yo'q) */
const COUNTRY_NAME: ExpressionSpecification = [
  "match",
  ["get", "iso_a2"],
  "UZ", "", // O'zbekiston nomi o'z hududlarimiz ustiga tushib qoladi — ko'rsatmaymiz
  "KZ", "Qozog'iston",
  "KG", "Qirg'iziston",
  "TJ", "Tojikiston",
  "TM", "Turkmaniston",
  "AF", "Afg'oniston",
  "IR", "Eron",
  "CN", "Xitoy",
  "RU", "Rossiya",
  "PK", "Pokiston",
  "IN", "Hindiston",
  "AZ", "Ozarbayjon",
  "MN", "Mo'g'uliston",
  NAME,
];

/**
 * Uslubni moslash (qatlam nomlariga emas, OpenMapTiles "source-layer"iga qarab — har qanday OpenFreeMap
 * uslubi uchun ishlaydi):
 *  - matnli yorliqlar → o'zbekcha lotin nomi, davlatlar → o'zbekcha;
 *  - OSM'dagi viloyat chegaralari va viloyat nomlari yashiriladi — ularni o'zimiz chizamiz
 *    (aks holda ikki xil chegara chizig'i va qiymatsiz ikkinchi nom chiqadi).
 */
function uzbekify(style: StyleSpecification): StyleSpecification {
  const layers = style.layers.map((orig) => {
    const l = { ...orig } as LayerSpecification & { "source-layer"?: string; filter?: unknown; layout?: Record<string, unknown> };
    const src = l["source-layer"];
    const filter = JSON.stringify(l.filter ?? "").replace(/\s+/g, "");
    const hide = () => {
      l.layout = { ...l.layout, visibility: "none" };
    };

    if (src === "boundary" && /"admin_level"\],(3|4)\]/.test(filter)) hide();

    if (l.type === "symbol" && l.layout?.["text-field"] !== undefined) {
      const tf = JSON.stringify(l.layout["text-field"]);
      if (!tf.includes("name")) return l; // yo'l raqamlari (ref) — o'zgartirmaymiz
      if (src === "place" && /"(state|province)"/.test(filter + l.id)) hide();
      else if (src === "place" && /country/.test(filter + l.id)) l.layout = { ...l.layout, "text-field": COUNTRY_NAME };
      else l.layout = { ...l.layout, "text-field": NAME };
    }
    return l as LayerSpecification;
  });
  return { ...style, layers };
}

// ---------------------------------------------------------------- yuklash

const cache = new Map<string, Promise<StyleSpecification>>();

/**
 * Asos xarita uslubi. `null` — fonsiz rejim tanlangan.
 * Tarmoq xatosi bo'lsa — rad etiladi (chaqiruvchi fonsiz rejimga o'tadi); keyingi safar qayta uriniladi.
 */
export function loadBasemap(kind: BasemapKind, theme: "light" | "dark"): Promise<StyleSpecification | null> {
  if (kind === "none") return Promise.resolve(null);
  const url = `${BASE_URL}/${STYLE_NAMES[kind][theme]}`;
  let p = cache.get(url);
  if (!p) {
    const ctl = new AbortController();
    const timer = window.setTimeout(() => ctl.abort(), 8000); // ichki tarmoqda uzoq kutib qolmaslik uchun
    p = fetch(url, { signal: ctl.signal })
      .then((r) => {
        if (!r.ok) throw new Error(`HTTP ${r.status}`);
        return r.json() as Promise<StyleSpecification>;
      })
      .then(uzbekify)
      .finally(() => clearTimeout(timer));
    p.catch(() => cache.delete(url));
    cache.set(url, p);
  }
  return p;
}

/** Uslubdagi birinchi matnli qatlam — o'z rang qatlamlarimizni undan oldin qo'yamiz (shahar nomlari ustida qolsin). */
export function firstSymbolLayer(style: StyleSpecification | null): string | undefined {
  return style?.layers.find((l) => l.type === "symbol")?.id;
}

// ---------------------------------------------------------------- foydalanuvchi tanlovi

const KEY = "school-agent.basemap";
const EVENT = "school-agent:basemap";

function readPref(): BasemapKind {
  const v = localStorage.getItem(KEY);
  return v === "simple" || v === "detailed" || v === "none" ? v : "simple";
}

/** Tanlov brauzerda saqlanadi va sahifadagi barcha xaritalarga birdan qo'llanadi. */
export function useBasemap(): [BasemapKind, (k: BasemapKind) => void] {
  const [kind, setKind] = useState<BasemapKind>(readPref);
  useEffect(() => {
    const sync = () => setKind(readPref());
    window.addEventListener(EVENT, sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener(EVENT, sync);
      window.removeEventListener("storage", sync);
    };
  }, []);
  const set = useCallback((k: BasemapKind) => {
    localStorage.setItem(KEY, k);
    window.dispatchEvent(new Event(EVENT));
  }, []);
  return [kind, set];
}
