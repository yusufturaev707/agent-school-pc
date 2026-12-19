import "maplibre-gl/dist/maplibre-gl.css";
import workerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?url";
import {
  AttributionControl,
  type ExpressionSpecification,
  FullscreenControl,
  type GeoJSONSource,
  Map as MapLibre,
  type MapGeoJSONFeature,
  NavigationControl,
  Popup,
  setWorkerUrl,
} from "maplibre-gl";
import { useEffect, useRef, useState } from "react";
import type { DevicePoint } from "../../api/types";
import { UZ_ATTRIBUTION } from "../../assets/uzRegions";
import { fmtNumber } from "../../lib/format";
import { STATUS_META } from "../Status";
import { blankStyle, loadBasemap, useBasemap } from "./basemap";

setWorkerUrl(workerUrl);

/*
 * Kompyuterlar sahifasi xaritasi — filtrga mos kompyuterlar maktab nuqtalarida (kompyuter joylashuvi =
 * maktab joylashuvi). Yaqin nuqtalar guruhlanadi (klaster), raqam — kompyuterlar soni. Rang — ko'pchilik
 * kompyuterlarning holati (onlayn / yoniq, aloqa yo'q / o'chiq). Nuqtani bossangiz — maktab ma'lumoti va
 * "faqat shu maktab" tugmasi. Asos xarita — OpenFreeMap (internet bo'lmasa fonsiz).
 */

const UZ: [[number, number], [number, number]] = [
  [55.9, 37.1],
  [73.2, 45.6],
];

/** CSS o'zgaruvchisi -> haqiqiy rang (MapLibre "var(--x)"ni tushunmaydi) */
function cssColor(v: string): string {
  const m = /^var\((--[^)]+)\)$/.exec(v);
  return m ? getComputedStyle(document.documentElement).getPropertyValue(m[1]).trim() : v;
}

function colors() {
  const cs = getComputedStyle(document.documentElement);
  return {
    bg: cs.getPropertyValue("--surface-1").trim(),
    ring: cs.getPropertyValue("--surface").trim(),
    ink: cs.getPropertyValue("--on-surface").trim(),
    online: cssColor(STATUS_META.online.color),
    noConn: cssColor(STATUS_META.no_connection.color),
    off: cssColor(STATUS_META.offline.color),
    theme: (document.documentElement.dataset.theme === "dark" ? "dark" : "light") as "light" | "dark",
  };
}

/** Ko'pchilik holat: onlayn ≥ qolganlari → yashil; aloqa yo'q ≥ o'chiq → sariq; aks holda kulrang */
function dominant(c: ReturnType<typeof colors>): ExpressionSpecification {
  const on: ExpressionSpecification = ["get", "online"];
  const nc: ExpressionSpecification = ["get", "no_connection"];
  const off: ExpressionSpecification = ["get", "offline"];
  return ["case", [">=", on, ["max", nc, off]], c.online, [">=", nc, off], c.noConn, c.off];
}

const esc = (s: string) => s.replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch]!);

export interface DeviceMapProps {
  points: DevicePoint[];
  /** Maktab tanlandi ("faqat shu maktab") */
  onPick?: (schoolId: number) => void;
}

export default function DeviceMap({ points, onPick }: DeviceMapProps) {
  const box = useRef<HTMLDivElement>(null);
  const mapRef = useRef<MapLibre | null>(null);
  const pickRef = useRef(onPick);
  pickRef.current = onPick;
  const pointsRef = useRef(points);
  pointsRef.current = points;
  const [styleGen, setStyleGen] = useState(0);
  const [theme, setTheme] = useState(colors().theme);
  const [basemap] = useBasemap();

  // Xarita bir marta yaratiladi
  useEffect(() => {
    if (!box.current) return;
    const map = new MapLibre({
      container: box.current,
      style: blankStyle(colors().bg),
      bounds: UZ,
      fitBoundsOptions: { padding: 24 },
      minZoom: 3,
      maxZoom: 17,
      attributionControl: false,
      cooperativeGestures: true, // sahifani aylantirganda xarita "ushlab qolmasin"
      dragRotate: false,
      locale: {
        "NavigationControl.ZoomIn": "Yaqinlashtirish",
        "NavigationControl.ZoomOut": "Uzoqlashtirish",
        "FullscreenControl.Enter": "To'liq ekran",
        "FullscreenControl.Exit": "To'liq ekrandan chiqish",
        "AttributionControl.ToggleAttribution": "Manba",
        "CooperativeGesturesHandler.WindowsHelpText": "Xaritani kattalashtirish: Ctrl + g'ildirak",
        "CooperativeGesturesHandler.MacHelpText": "Xaritani kattalashtirish: ⌘ + g'ildirak",
        "CooperativeGesturesHandler.MobileHelpText": "Xaritani surish uchun ikki barmoq bilan",
      },
    });
    map.addControl(new NavigationControl({ showCompass: false }), "top-right");
    map.addControl(new FullscreenControl({ container: box.current.parentElement ?? undefined }), "top-right");
    map.addControl(new AttributionControl({ compact: true, customAttribution: UZ_ATTRIBUTION }), "bottom-right");
    map.on("style.load", () => setStyleGen((g) => g + 1));
    map.on("styleimagemissing", (e) => {
      if (!map.hasImage(e.id)) map.addImage(e.id, { width: 1, height: 1, data: new Uint8Array(4) });
    });

    // Klaster bosilsa — yaqinlashtiramiz; nuqta bosilsa — maktab ma'lumoti
    map.on("click", "dm-clusters", async (e) => {
      const f = e.features?.[0];
      if (!f) return;
      const src = map.getSource("dm") as GeoJSONSource;
      const zoom = await src.getClusterExpansionZoom(f.properties.cluster_id as number);
      map.easeTo({ center: (f.geometry as { coordinates: [number, number] }).coordinates, zoom });
    });
    map.on("click", "dm-points", (e) => {
      const f = e.features?.[0] as MapGeoJSONFeature | undefined;
      if (!f) return;
      const p = f.properties as unknown as DevicePoint;
      const el = document.createElement("div");
      el.className = "dm-pop";
      el.innerHTML =
        `<b>${esc(p.name)}</b>` +
        `<div class="dm-pop__rows">` +
        `<span><i style="background:${cssColor(STATUS_META.online.color)}"></i>${esc(STATUS_META.online.label)}<em>${fmtNumber(p.online)}</em></span>` +
        `<span><i style="background:${cssColor(STATUS_META.no_connection.color)}"></i>${esc(STATUS_META.no_connection.label)}<em>${fmtNumber(p.no_connection)}</em></span>` +
        `<span><i style="background:${cssColor(STATUS_META.offline.color)}"></i>${esc(STATUS_META.offline.label)}<em>${fmtNumber(p.offline)}</em></span>` +
        `</div><div class="dm-pop__total">Jami: <b>${fmtNumber(p.total)}</b> ta kompyuter</div>`;
      if (pickRef.current) {
        const btn = document.createElement("button");
        btn.className = "btn btn-sm";
        btn.textContent = "Faqat shu maktab";
        btn.onclick = () => {
          popup.remove();
          pickRef.current?.(p.school_id);
        };
        el.appendChild(btn);
      }
      const popup = new Popup({ closeButton: true, maxWidth: "18rem" })
        .setLngLat((f.geometry as { coordinates: [number, number] }).coordinates)
        .setDOMContent(el)
        .addTo(map);
    });
    for (const layer of ["dm-clusters", "dm-points"]) {
      map.on("mouseenter", layer, () => (map.getCanvas().style.cursor = "pointer"));
      map.on("mouseleave", layer, () => (map.getCanvas().style.cursor = ""));
    }

    mapRef.current = map;
    const ro = new ResizeObserver(() => map.resize());
    ro.observe(box.current);
    const mo = new MutationObserver(() => setTheme(colors().theme));
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      ro.disconnect();
      mo.disconnect();
      map.remove();
      mapRef.current = null;
    };
  }, []);

  // Asos xarita: mavzu yoki tanlov o'zgarsa qayta yuklanadi (o'z qatlamlarimiz style.load'da qayta qo'shiladi)
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    let alive = true;
    loadBasemap(basemap, theme).then(
      (style) => alive && map.setStyle(style ?? blankStyle(colors().bg), { diff: false }),
      () => alive && map.setStyle(blankStyle(colors().bg), { diff: false }),
    );
    return () => {
      alive = false;
    };
  }, [basemap, theme]);

  // O'z qatlamlarimiz (har yangi uslubda)
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !styleGen || map.getSource("dm")) return;
    const c = colors();
    map.addSource("dm", {
      type: "geojson",
      data: toGeoJSON(pointsRef.current),
      cluster: true,
      clusterRadius: 44,
      clusterMaxZoom: 13,
      clusterProperties: {
        total: ["+", ["get", "total"]],
        online: ["+", ["get", "online"]],
        no_connection: ["+", ["get", "no_connection"]],
        offline: ["+", ["get", "offline"]],
      },
    });
    const radius: ExpressionSpecification = ["interpolate", ["linear"], ["sqrt", ["get", "total"]], 1, 7, 10, 16, 40, 30];
    map.addLayer({
      id: "dm-clusters",
      type: "circle",
      source: "dm",
      filter: ["has", "point_count"],
      paint: { "circle-color": dominant(c), "circle-opacity": 0.85, "circle-radius": radius, "circle-stroke-width": 2, "circle-stroke-color": c.ring },
    });
    map.addLayer({
      id: "dm-points",
      type: "circle",
      source: "dm",
      filter: ["!", ["has", "point_count"]],
      paint: { "circle-color": dominant(c), "circle-radius": ["interpolate", ["linear"], ["sqrt", ["get", "total"]], 1, 6, 10, 12], "circle-stroke-width": 2, "circle-stroke-color": c.ring },
    });
    // Raqamlar — faqat shrift (glyphs) bor uslubda; fonsiz rejimda doira o'zi qoladi
    if (map.getStyle().glyphs) {
      map.addLayer({
        id: "dm-count",
        type: "symbol",
        source: "dm",
        filter: ["has", "point_count"],
        layout: { "text-field": ["to-string", ["get", "total"]], "text-size": 11, "text-font": ["Noto Sans Bold"], "text-allow-overlap": true },
        paint: { "text-color": "#fff", "text-halo-color": "rgba(0,0,0,.35)", "text-halo-width": 1 },
      });
    }
  }, [styleGen]);

  // Ma'lumot yangilanganda — manba va ko'rinish (filtr o'zgarganda natijaga yaqinlashtiramiz)
  const lastKey = useRef("");
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    (map.getSource("dm") as GeoJSONSource | undefined)?.setData(toGeoJSON(points));
    const key = points.map((p) => p.school_id).join(",");
    if (key === lastKey.current) return; // faqat holat raqamlari o'zgardi — ko'rinish joyida qoladi
    lastKey.current = key;
    if (points.length === 0) return;
    let w = 180, s = 90, e = -180, n = -90;
    for (const p of points) {
      w = Math.min(w, p.lon);
      e = Math.max(e, p.lon);
      s = Math.min(s, p.lat);
      n = Math.max(n, p.lat);
    }
    map.fitBounds(
      [
        [w, s],
        [e, n],
      ],
      { padding: 48, maxZoom: 13, duration: 600 },
    );
  }, [points, styleGen]);

  return <div ref={box} className="geomap devmap" role="region" aria-label="Kompyuterlar xaritasi" />;
}

function toGeoJSON(points: DevicePoint[]) {
  return {
    type: "FeatureCollection" as const,
    features: points.map((p) => ({ type: "Feature" as const, geometry: { type: "Point" as const, coordinates: [p.lon, p.lat] }, properties: p })),
  };
}
