// Hisobot holati: nima (ko'rsatkichlar), qaysi kesimda, qanday filtr va davr bilan, qaysi grafikda.
// Holat URL'da saqlanadi (?r=...) — havolani yuborsangiz, hamkasbingiz aynan shu hisobotni ko'radi.
import type { AnalyticsRequest, Catalog, CatalogDimension, CatalogMetric } from "../../api/analytics";
import { dimSupports } from "../../api/analytics";
import { isoDay } from "../../lib/format";
import { addDays, resolveRange, type RangeKey } from "../../lib/range";

export type ChartType = "auto" | "kpi" | "bar" | "column" | "line" | "area" | "donut" | "heatmap" | "map" | "table";

export interface Report {
  metrics: string[];
  dims: string[];
  filters: Record<string, string[]>;
  range: RangeKey | "custom";
  from?: string;
  to?: string;
  chart: ChartType;
  sort?: string;
  desc?: boolean;
  limit: number;
}

export const EMPTY_REPORT: Report = { metrics: [], dims: [], filters: {}, range: "7d", chart: "auto", limit: 100 };

export const MAX_METRICS = 6;

/** Hisobotdan server so'rovi. */
export function toRequest(r: Report): AnalyticsRequest | null {
  if (r.metrics.length === 0) return null;
  let from = r.from;
  let to = r.to;
  if (r.range !== "custom") {
    const rr = resolveRange(r.range);
    from = isoDay(rr.from);
    to = isoDay(addDays(rr.to, -1));
  }
  const filters = Object.fromEntries(Object.entries(r.filters).filter(([, v]) => v.length > 0));
  return {
    metrics: r.metrics,
    dimensions: r.dims,
    filters: Object.keys(filters).length ? filters : undefined,
    from,
    to,
    sort: r.sort,
    desc: r.desc,
    limit: r.limit,
  };
}

export function encodeReport(r: Report): string {
  return JSON.stringify(r);
}

export function decodeReport(s: string | null): Report | null {
  if (!s) return null;
  try {
    const r = JSON.parse(s) as Partial<Report>;
    if (!Array.isArray(r.metrics)) return null;
    return { ...EMPTY_REPORT, ...r, filters: r.filters ?? {}, dims: r.dims ?? [] } as Report;
  } catch {
    return null;
  }
}

/** Tanlangan ko'rsatkichlar manbalariga mos kesimlar. */
export function allowedDims(catalog: Catalog, metrics: string[]): CatalogDimension[] {
  const sources = new Set(metrics.map((id) => catalog.metrics.find((m) => m.id === id)?.source));
  return catalog.dimensions.filter((d) => [...sources].every((s) => dimSupports(d, catalog.sources.find((x) => x.id === s))));
}

/** Ko'rsatkichni qo'shish mumkinmi (tanlangan kesim va filtrlar uning manbasida ishlaydimi). */
export function metricAllowed(catalog: Catalog, m: CatalogMetric, r: Report): boolean {
  const src = catalog.sources.find((s) => s.id === m.source);
  const used = [...r.dims, ...Object.keys(r.filters)];
  return used.every((id) => {
    const d = catalog.dimensions.find((x) => x.id === id);
    return d ? dimSupports(d, src) : true;
  });
}

/** Hisobot hech narsani "buzmaydigan" qilib tozalanadi (ko'rsatkich olib tashlanganda va h.k.). */
export function sanitize(catalog: Catalog, r: Report): Report {
  const ok = new Set(allowedDims(catalog, r.metrics).map((d) => d.id));
  const dims = r.dims.filter((d) => ok.has(d));
  const filters = Object.fromEntries(Object.entries(r.filters).filter(([k]) => ok.has(k)));
  const cols = [...dims, ...r.metrics];
  return { ...r, dims, filters, sort: r.sort && cols.includes(r.sort) ? r.sort : undefined };
}

/** Avtomatik sarlavha: "Onlayn ulushi, Kompyuterlar soni — Hudud bo'yicha" */
export function reportTitle(catalog: Catalog, r: Report): string {
  const m = r.metrics.map((id) => catalog.metrics.find((x) => x.id === id)?.label ?? id).join(", ");
  const d = r.dims.map((id) => catalog.dimensions.find((x) => x.id === id)?.label.toLowerCase() ?? id);
  return d.length ? `${m} — ${d.join(" va ")} bo'yicha` : m;
}

// Drill-down: hudud -> tuman -> maktab
export const DRILL: Record<string, string> = { region: "district", district: "school" };
