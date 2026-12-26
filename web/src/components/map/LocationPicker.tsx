import "maplibre-gl/dist/maplibre-gl.css";
import workerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?url";
import { AttributionControl, FullscreenControl, type GeoJSONSource, Map as MapLibre, Marker, NavigationControl, setWorkerUrl } from "maplibre-gl";
import { useEffect, useRef, useState } from "react";
import type { DistrictProps, Feature } from "../../api/geo";
import { UZ_ATTRIBUTION } from "../../assets/uzRegions";
import type { LatLon } from "../../lib/orgSuggest";
import { blankStyle, loadBasemap, useBasemap } from "./basemap";

setWorkerUrl(workerUrl);

/*
 * Xaritadan nuqta tanlash (maktab joylashuvi). Bosish — nuqta qo'yadi, belgini sudrab aniqlashtirish mumkin.
 * Tuman chegarasi va tumandagi boshqa maktablar (kulrang) mo'ljal uchun ko'rsatiladi.
 * Fon — "batafsil" OpenFreeMap (ko'chalar, binolar); foydalanuvchi "fonsiz"ni tanlagan yoki internet bo'lmasa — faqat chegara.
 */

const UZ: [number, number, number, number] = [55.9, 37.1, 73.2, 45.6];
const css = (v: string) => getComputedStyle(document.documentElement).getPropertyValue(v).trim();
const themeNow = () => (document.documentElement.dataset.theme === "dark" ? "dark" : "light") as "light" | "dark";

export interface LocationPickerProps {
  value: LatLon | null;
  onChange: (p: LatLon) => void;
  /** Tuman chegarasi — xarita shu yerga yaqinlashadi */
  area?: Feature<DistrictProps>;
  others: { name: string; lat: number; lon: number }[];
}

export default function LocationPicker({ value, onChange, area, others }: LocationPickerProps) {
  const box = useRef<HTMLDivElement>(null);
  const mapRef = useRef<MapLibre | null>(null);
  const markerRef = useRef<Marker | null>(null);
  const changeRef = useRef(onChange);
  changeRef.current = onChange;
  const start = useRef(value);
  const [styleGen, setStyleGen] = useState(0);
  const [theme, setTheme] = useState(themeNow);
  const [basemap] = useBasemap();

  useEffect(() => {
    if (!box.current) return;
    const map = new MapLibre({
      container: box.current,
      style: blankStyle(css("--surface-1")),
      ...(start.current ? { center: [start.current.lon, start.current.lat] as [number, number], zoom: 14 } : { bounds: UZ, fitBoundsOptions: { padding: 12 } }),
      minZoom: 3,
      maxZoom: 18,
      attributionControl: false,
      dragRotate: false,
      locale: {
        "NavigationControl.ZoomIn": "Yaqinlashtirish",
        "NavigationControl.ZoomOut": "Uzoqlashtirish",
        "FullscreenControl.Enter": "To'liq ekran",
        "FullscreenControl.Exit": "To'liq ekrandan chiqish",
        "AttributionControl.ToggleAttribution": "Manba",
      },
    });
    map.touchZoomRotate.disableRotation();
    map.addControl(new NavigationControl({ showCompass: false }), "top-right");
    map.addControl(new FullscreenControl({ container: box.current.parentElement ?? undefined }), "top-right");
    map.addControl(new AttributionControl({ compact: true, customAttribution: UZ_ATTRIBUTION }), "bottom-right");
    // Manba yozuvi kichik xaritani to'sib turmasin: 5 soniyadan keyin "i" tugmasiga yig'iladi (bosilsa — ochiladi)
    const el = box.current;
    const fold = window.setTimeout(() => el.querySelector(".maplibregl-compact-show")?.classList.remove("maplibregl-compact-show"), 5000);
    map.getCanvas().style.cursor = "crosshair";
    map.on("style.load", () => setStyleGen((g) => g + 1));
    map.on("styleimagemissing", (e) => {
      if (!map.hasImage(e.id)) map.addImage(e.id, { width: 1, height: 1, data: new Uint8Array(4) });
    });
    map.on("click", (e) => changeRef.current({ lat: e.lngLat.lat, lon: e.lngLat.lng }));
    map.on("mousemove", "lp-others", (e) => (map.getCanvas().title = String(e.features?.[0]?.properties.name ?? "")));
    map.on("mouseleave", "lp-others", () => (map.getCanvas().title = ""));
    mapRef.current = map;
    const ro = new ResizeObserver(() => map.resize());
    ro.observe(box.current);
    const mo = new MutationObserver(() => setTheme(themeNow()));
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      window.clearTimeout(fold);
      ro.disconnect();
      mo.disconnect();
      map.remove();
      mapRef.current = null;
      markerRef.current = null;
    };
  }, []);

  // Asos xarita; uslub almashganda o'z qatlamlarimiz pastdagi effektda qayta qo'shiladi (styleGen)
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    let alive = true;
    const blank = () => alive && map.setStyle(blankStyle(css("--surface-1")), { diff: false });
    loadBasemap(basemap === "none" ? "none" : "detailed", theme).then((style) => (style ? alive && map.setStyle(style, { diff: false }) : blank()), blank);
    return () => {
      alive = false;
    };
  }, [basemap, theme]);

  // Tuman chegarasi va boshqa maktablar
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !styleGen) return;
    const areaData = { type: "FeatureCollection", features: area ? [area] : [] };
    const othersData = {
      type: "FeatureCollection",
      features: others.map((o) => ({ type: "Feature", properties: { name: o.name }, geometry: { type: "Point", coordinates: [o.lon, o.lat] } })),
    };
    if (map.getSource("lp-area")) {
      (map.getSource("lp-area") as GeoJSONSource).setData(areaData as never);
      (map.getSource("lp-others") as GeoJSONSource).setData(othersData as never);
      return;
    }
    map.addSource("lp-area", { type: "geojson", data: areaData as never });
    map.addSource("lp-others", { type: "geojson", data: othersData as never });
    map.addLayer({ id: "lp-area", type: "line", source: "lp-area", paint: { "line-color": css("--primary"), "line-width": 2, "line-dasharray": [2, 1.5] } });
    map.addLayer({
      id: "lp-others",
      type: "circle",
      source: "lp-others",
      paint: { "circle-radius": 5, "circle-color": css("--outline"), "circle-stroke-color": css("--surface"), "circle-stroke-width": 1.5 },
    });
  }, [styleGen, area, others]);

  // Tuman almashsa — o'sha yerga (nuqta hali qo'yilmagan bo'lsa)
  const areaId = area?.properties.id;
  useEffect(() => {
    const b = area?.properties.bbox;
    if (b && !value) mapRef.current?.fitBounds(b, { padding: 16, animate: false });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- faqat tuman almashganda
  }, [areaId]);

  // Belgi: qiymat bilan birga yuradi (koordinata qo'lda yozilganda ham)
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    if (!value) {
      markerRef.current?.remove();
      markerRef.current = null;
      return;
    }
    const at: [number, number] = [value.lon, value.lat];
    if (!markerRef.current) {
      const mk = new Marker({ draggable: true, color: css("--primary") }).setLngLat(at).addTo(map);
      mk.on("dragend", () => {
        const p = mk.getLngLat();
        changeRef.current({ lat: p.lat, lon: p.lng });
      });
      markerRef.current = mk;
    } else markerRef.current.setLngLat(at);
    if (!map.getBounds().contains(at)) map.jumpTo({ center: at, zoom: Math.max(map.getZoom(), 14) });
  }, [value]);

  return (
    <div className="geomap locpick">
      <div ref={box} className="geomap__canvas" />
    </div>
  );
}
