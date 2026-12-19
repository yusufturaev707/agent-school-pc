import { UZ_REGIONS, UZ_VIEWBOX } from "../../assets/uzRegions";
import { TipRow, TipTitle, useTip } from "../Tooltip";
import { SeqLegend } from "./Heatmap";
import { seqBins } from "./palette";

/**
 * Bazadagi hudud kodi -> xarita geometriyasi ID'si. Geo ID'ning o'zi ham qabul qilinadi
 * (masalan, hudud kodi sifatida "an" ishlatilgan bo'lsa).
 */
const CODE_TO_GEO: Record<string, string> = {
  qr: "qr", qoraqalpogiston: "qr", andijon: "an", buxoro: "bx", jizzax: "jz", qashqadaryo: "qq", navoiy: "nv",
  namangan: "nm", samarqand: "sm", surxondaryo: "sx", sirdaryo: "sd", toshvil: "tv", fargona: "fr", xorazm: "xr", toshkent: "ts",
};
const GEO_IDS = new Set(UZ_REGIONS.map((r) => r.id));

export function geoIdFor(code: string | undefined): string | undefined {
  if (!code) return undefined;
  const c = code.toLowerCase();
  return CODE_TO_GEO[c] ?? (GEO_IDS.has(c) ? c : undefined);
}

export interface MapDatum {
  /** Bazadagi hudud kodi (regions.code) */
  code: string;
  /** Hudud ID'si (bosilganda) */
  id: string;
  name: string;
  value: number | null;
  extra?: string;
}

/**
 * O'zbekiston hududlari bo'yicha xarita (choropleth). Tashqi xarita serverlari ishlatilmaydi —
 * ichki tarmoqda ham ishlaydi. Rang — bitta tusdagi ketma-ket shkala.
 */
export function RegionMap({
  data,
  format,
  onSelect,
  selected,
}: {
  data: MapDatum[];
  format: (v: number) => string;
  onSelect?: (id: string) => void;
  selected?: string;
}) {
  const tip = useTip();
  const byGeo = new Map<string, MapDatum>();
  data.forEach((d) => {
    const g = geoIdFor(d.code);
    if (g) byGeo.set(g, d);
  });
  const vals = data.map((d) => d.value).filter((v): v is number => v !== null);
  const min = Math.min(...vals, 0);
  const max = Math.max(...vals, 0);
  const bins = seqBins(min, max);
  const unmatched = data.filter((d) => !geoIdFor(d.code));

  return (
    <div className="chart">
      <svg className="uzmap" viewBox={`0 0 ${UZ_VIEWBOX.width} ${UZ_VIEWBOX.height}`} role="img" aria-label="Hududlar xaritasi">
        {UZ_REGIONS.map((r) => {
          const d = byGeo.get(r.id);
          const has = d && d.value !== null;
          return (
            <path
              key={r.id}
              d={r.d}
              className={["region", !has && "no-data", d && selected === d.id && "is-selected"].filter(Boolean).join(" ")}
              fill={has ? bins.color(d!.value!) : undefined}
              onClick={d && onSelect ? () => onSelect(d.id) : undefined}
              onKeyDown={d && onSelect ? (e) => e.key === "Enter" && onSelect(d.id) : undefined}
              {...tip(
                d ? (
                  <>
                    <TipTitle>{d.name}</TipTitle>
                    <TipRow value={d.value === null ? "Ma'lumot yo'q" : format(d.value)} label="" />
                    {d.extra && <div className="muted small">{d.extra}</div>}
                  </>
                ) : (
                  <span className="muted">Bu hudud tizimda yo'q</span>
                ),
              )}
            />
          );
        })}
        {UZ_REGIONS.map((r) => {
          const d = byGeo.get(r.id);
          if (!d || d.value === null || r.id === "ts") return null; // Toshkent shahri juda kichik — faqat tooltip
          return (
            <text key={r.id} x={r.cx} y={r.cy} className="v">
              {format(d.value)}
            </text>
          );
        })}
      </svg>
      <div className="row-between" style={{ marginTop: 8 }}>
        <SeqLegend min={min} max={max} format={format} />
        <span className="map-attrib">Chegaralar: © OpenStreetMap contributors (ODbL), soddalashtirilgan</span>
      </div>
      {unmatched.length > 0 && (
        <p className="muted small">Xaritada ko'rsatilmadi (kod mos emas): {unmatched.map((u) => u.name).join(", ")}</p>
      )}
    </div>
  );
}
