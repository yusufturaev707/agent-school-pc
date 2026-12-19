// Dinamik statistika (/api/analytics/*) — turlar va hook'lar.
import { useEffect, useState } from "react";
import { api, qs } from "./client";

export type Unit = "count" | "percent" | "hours" | "gb";

export interface CatalogSource {
  id: string;
  label: string;
  snapshot: boolean;
  hourly: boolean;
}

export interface CatalogMetric {
  id: string;
  label: string;
  unit: Unit;
  source: string;
  desc?: string;
}

export interface CatalogDimension {
  id: string;
  label: string;
  group: string;
  time: boolean;
  hour: boolean;
  sources?: string[];
}

export interface Catalog {
  sources: CatalogSource[];
  metrics: CatalogMetric[];
  dimensions: CatalogDimension[];
}

export interface AnalyticsRequest {
  metrics: string[];
  dimensions?: string[];
  filters?: Record<string, string[]>;
  /** YYYY-MM-DD (Toshkent), kiritilgan */
  from?: string;
  to?: string;
  sort?: string;
  desc?: boolean;
  limit?: number;
}

export interface ResultColumn {
  id: string;
  label: string;
  kind: "dimension" | "metric";
  unit?: Unit;
  time?: boolean;
}

export interface DimValue {
  key: string;
  label: string;
  meta?: string;
}

export interface ResultRow {
  dims: DimValue[];
  values: (number | null)[];
}

export interface AnalyticsResult {
  columns: ResultColumn[];
  rows: ResultRow[];
  total: number;
  truncated: boolean;
  from?: string;
  to?: string;
  took_ms: number;
}

/** Doira (RBAC tekshiruvi serverda): berilmasa — foydalanuvchining o'z doirasi. */
export interface Scope {
  level?: string | null;
  id?: string | number | null;
}

export const runAnalytics = (req: AnalyticsRequest, scope: Scope = {}) =>
  api<AnalyticsResult>(`/api/analytics/query${qs({ level: scope.level, id: scope.id })}`, { method: "POST", body: req });

export interface AsyncState<T> {
  data: T | undefined;
  error: string | null;
  loading: boolean;
}

/**
 * So'rov o'zgarsa (JSON bo'yicha solishtiriladi) — qayta yuklaydi. `req = null` — hech narsa qilmaydi.
 * `nonce` oshirilsa — majburan qayta yuklash (jonli yangilanish uchun).
 */
export function useAnalytics(req: AnalyticsRequest | null, scope: Scope = {}, nonce = 0): AsyncState<AnalyticsResult> {
  const key = req ? JSON.stringify([req, scope.level ?? null, scope.id ?? null]) : null;
  const [state, setState] = useState<AsyncState<AnalyticsResult>>({ data: undefined, error: null, loading: key !== null });
  useEffect(() => {
    if (key === null) return;
    const [r, level, id] = JSON.parse(key) as [AnalyticsRequest, string | null, string | null];
    let cancelled = false;
    setState((s) => ({ ...s, loading: true }));
    runAnalytics(r, { level, id })
      .then((data) => !cancelled && setState({ data, error: null, loading: false }))
      .catch((e: Error) => !cancelled && setState((s) => ({ ...s, error: e.message, loading: false })));
    return () => {
      cancelled = true;
    };
  }, [key, nonce]);
  return state;
}

let catalogPromise: Promise<Catalog> | null = null;

/** Katalog bir marta yuklanadi (o'zgarmaydi). */
export function useCatalog(): Catalog | undefined {
  const [catalog, setCatalog] = useState<Catalog>();
  useEffect(() => {
    catalogPromise ??= api<Catalog>("/api/analytics/catalog").catch((e) => {
      catalogPromise = null;
      throw e;
    });
    let alive = true;
    catalogPromise.then((c) => alive && setCatalog(c)).catch(() => {});
    return () => {
      alive = false;
    };
  }, []);
  return catalog;
}

export const fetchValues = (dim: string, scope: Scope = {}) =>
  api<{ items: DimValue[] }>(`/api/analytics/values${qs({ dim, level: scope.level, id: scope.id, limit: 300 })}`).then((r) => r.items);

/** Kesim shu manbada ishlaydimi (server bilan bir xil qoida). */
export function dimSupports(d: CatalogDimension, src: CatalogSource | undefined): boolean {
  if (!src) return false;
  if (d.time && src.snapshot) return false;
  if (d.hour && !src.hourly) return false;
  return !d.sources?.length || d.sources.includes(src.id);
}

/** Bir qator natija: kesim kaliti -> ko'rsatkich qiymati (kichik grafiklar uchun qulay). */
export function valueMap(res: AnalyticsResult | undefined, metricIndex = 0): Map<string, number> {
  const m = new Map<string, number>();
  res?.rows.forEach((r) => m.set(r.dims[0]?.key ?? "", r.values[metricIndex] ?? 0));
  return m;
}
