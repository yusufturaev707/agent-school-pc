import { useMemo, useState } from "react";
import type { AnalyticsResult, Catalog, ResultColumn, ResultRow } from "../../api/analytics";
import { BarList } from "../../components/charts/BarList";
import { Columns } from "../../components/charts/Columns";
import { Donut } from "../../components/charts/Donut";
import { GroupedBars } from "../../components/charts/GroupedBars";
import { Heatmap } from "../../components/charts/Heatmap";
import { LineChart, type XPoint } from "../../components/charts/LineChart";
import { MAX_SERIES, SERIES } from "../../components/charts/palette";
import { RegionMap } from "../../components/charts/RegionMap";
import { fmtNumber, fmtUnit, UNIT_LABEL } from "../../lib/format";
import type { ChartType, Report } from "./report";

/** Natijaga mos grafik turlari (birinchisi — "avtomatik" tanlov). */
export function chartOptions(r: Report, res: AnalyticsResult | undefined, catalog: Catalog): ChartType[] {
  const dims = r.dims.map((id) => catalog.dimensions.find((d) => d.id === id));
  if (dims.length === 0) return ["kpi", "table"];
  const times = dims.filter((d) => d?.time).length;
  if (dims.length === 1) {
    if (times) return ["line", "area", "column", "table"];
    const opts: ChartType[] = ["bar", "column"];
    if (r.dims[0] === "region") opts.unshift("map");
    if ((res?.rows.length ?? 0) <= 10) opts.push("donut");
    return [...opts, "table"];
  }
  if (times === 2) return ["heatmap", "line", "column", "table"];
  if (times === 1) return ["line", "column", "heatmap", "table"];
  return ["heatmap", "bar", "table"];
}

export const CHART_LABEL: Record<ChartType, string> = {
  auto: "Avto",
  kpi: "Raqamlar",
  bar: "Gorizontal",
  column: "Ustunli",
  line: "Chiziqli",
  area: "Maydonli",
  donut: "Halqa",
  heatmap: "Issiqlik",
  map: "Xarita",
  table: "Jadval",
};

/** Vaqt kesimi kalitidan qisqa yozuv: 2026-03-14 -> 14.03 */
export function shortLabel(dimId: string, key: string, label: string): string {
  switch (dimId) {
    case "day":
    case "week": {
      const [, m, d] = key.split("-");
      return `${d}.${m}`;
    }
    case "month": {
      const [y, m] = key.split("-");
      return `${m}.${y}`;
    }
    case "hour": {
      const [date, time] = key.split("T");
      const [, m, d] = date.split("-");
      return `${d}.${m} ${time}`;
    }
    default:
      return label;
  }
}

export function longLabel(dimId: string, key: string, label: string): string {
  if (dimId === "day" || dimId === "week") return key.split("-").reverse().join(".") + (dimId === "week" ? " haftasi" : "");
  return shortLabel(dimId, key, label);
}

const numericKey = (a: string, b: string) => {
  const x = Number(a);
  const y = Number(b);
  return Number.isFinite(x) && Number.isFinite(y) ? x - y : a.localeCompare(b);
};

/**
 * Hisobot grafigi. Qoidalar:
 * - bitta Y o'qi: birligi har xil ko'rsatkichlar alohida kichik grafiklarda (small multiples);
 * - ikkinchi kesim — seriyalar: eng kattasi 8 ta (qolgani jadvalda);
 * - rang seriyaga bog'langan (tartib — qiymat bo'yicha, bir natija ichida barqaror).
 */
export function ReportChart({
  result,
  catalog,
  chart,
  onDrill,
}: {
  result: AnalyticsResult;
  catalog: Catalog;
  chart: ChartType;
  onDrill?: (dimIndex: number, key: string) => void;
}) {
  const cols = result.columns;
  const dimCols = cols.filter((c) => c.kind === "dimension");
  const metricCols = cols.filter((c) => c.kind === "metric");
  const rows = result.rows;
  const fmt = (c: ResultColumn) => (v: number) => fmtUnit(v, c.unit);

  if (rows.length === 0) return <p className="empty">Tanlangan shartlar bo'yicha ma'lumot yo'q</p>;
  if (chart === "table") return null;

  // ---------------- 0 kesim: katta raqamlar
  if (dimCols.length === 0) {
    return (
      <div className="stat-strip">
        {metricCols.map((c, i) => (
          <div key={c.id} className="stat" style={{ background: "var(--surface-1)" }}>
            <span className="stat__k">{c.label}</span>
            <span className="stat__v" style={{ fontSize: 34 }}>
              {fmtUnit(rows[0]?.values[i], c.unit)}
            </span>
            <span className="stat__s">{catalog.metrics.find((m) => m.id === c.id)?.desc}</span>
          </div>
        ))}
      </div>
    );
  }

  // Birligi bir xil ko'rsatkichlar guruhlari (bitta grafikda — bitta o'q)
  const unitGroups = new Map<string, number[]>();
  metricCols.forEach((c, i) => unitGroups.set(c.unit ?? "count", [...(unitGroups.get(c.unit ?? "count") ?? []), i]));
  const groups = [...unitGroups.entries()];

  // ---------------- 1 kesim
  if (dimCols.length === 1) {
    const d = dimCols[0];
    const ordered = d.time ? [...rows].sort((a, b) => numericKey(a.dims[0].key, b.dims[0].key)) : rows;
    const x: XPoint[] = ordered.map((r) => ({ key: r.dims[0].key, label: shortLabel(d.id, r.dims[0].key, r.dims[0].label), title: longLabel(d.id, r.dims[0].key, r.dims[0].label) }));

    if (chart === "map") {
      const c = metricCols[0];
      return (
        <>
          <RegionMap
            data={rows.map((r) => ({
              code: r.dims[0].meta ?? "",
              id: r.dims[0].key,
              name: r.dims[0].label,
              value: r.values[0],
              extra: metricCols.slice(1).map((mc, j) => `${mc.label}: ${fmtUnit(r.values[j + 1], mc.unit)}`).join(" · ") || undefined,
            }))}
            format={fmt(c)}
            onSelect={onDrill ? (key) => onDrill(0, key) : undefined}
          />
          {metricCols.length > 1 && <p className="muted small">Xaritada «{c.label}»; qolgan ko'rsatkichlar tooltip va jadvalda.</p>}
        </>
      );
    }

    if (chart === "donut") {
      const c = metricCols[0];
      const top = rows.slice(0, MAX_SERIES);
      return (
        <>
          <Donut parts={top.map((r, i) => ({ key: r.dims[0].key, label: r.dims[0].label, value: Math.max(0, r.values[0] ?? 0), color: SERIES[i] }))} format={fmt(c)} centerLabel={c.label.toLowerCase()} size={200} />
          {(metricCols.length > 1 || rows.length > MAX_SERIES) && <p className="muted small">Halqada «{c.label}» va eng katta {MAX_SERIES} ta qism; to'liq — jadvalda.</p>}
        </>
      );
    }

    return (
      <div className={groups.length > 1 || chart === "column" ? "multiples" : undefined}>
        {groups.flatMap(([unit, idx]) => {
          if (chart === "column") {
            // Ustunli grafikda har ko'rsatkich alohida (ustma-ust qo'yish ma'nosiz bo'lardi)
            return idx.map((i) => (
              <div key={metricCols[i].id}>
                {(groups.length > 1 || idx.length > 1) && <h4>{metricCols[i].label}</h4>}
                <Columns
                  x={x}
                  series={[{ key: metricCols[i].id, label: metricCols[i].label, color: SERIES[i], values: ordered.map((r) => r.values[i]) }]}
                  format={fmt(metricCols[i])}
                  yLabel={UNIT_LABEL[unit]}
                />
              </div>
            ));
          }
          const series = idx.map((i) => ({ key: metricCols[i].id, label: metricCols[i].label, color: SERIES[i], values: ordered.map((r) => r.values[i]) }));
          const title = groups.length > 1 ? <h4>{idx.map((i) => metricCols[i].label).join(", ")}</h4> : null;
          if (chart === "line" || chart === "area") {
            return [
              <div key={unit}>
                {title}
                <LineChart x={x} series={series} format={fmt(metricCols[idx[0]])} area={chart === "area"} yLabel={UNIT_LABEL[unit]} />
              </div>,
            ];
          }
          // bar
          if (series.length === 1) {
            const i = idx[0];
            return [
              <div key={unit}>
                {title}
                <BarList
                  items={ordered.map((r) => ({
                    key: r.dims[0].key,
                    label: r.dims[0].label,
                    value: r.values[i] ?? 0,
                    extra: metricCols.filter((_, j) => j !== i).map((mc) => `${mc.label}: ${fmtUnit(r.values[metricCols.indexOf(mc)], mc.unit)}`).join(" · ") || undefined,
                  }))}
                  format={fmt(metricCols[i])}
                  onSelect={onDrill ? (key) => onDrill(0, key) : undefined}
                />
              </div>,
            ];
          }
          return [
            <div key={unit}>
              {title}
              <GroupedBars
                groups={ordered.map((r) => ({ key: r.dims[0].key, label: r.dims[0].label, values: idx.map((i) => r.values[i]) }))}
                series={series}
                format={fmt(metricCols[idx[0]])}
                onSelect={onDrill ? (key) => onDrill(0, key) : undefined}
              />
            </div>,
          ];
        })}
      </div>
    );
  }

  // ---------------- 2 kesim: bitta ko'rsatkich, ikkinchi kesim — seriyalar
  return <TwoDimChart dims={dimCols} metric={metricCols[0]} rows={rows} chart={chart} extraMetrics={metricCols.length - 1} onDrill={onDrill} />;
}

function TwoDimChart({
  dims,
  metric,
  rows,
  chart,
  extraMetrics,
  onDrill,
}: {
  dims: ResultColumn[];
  metric: ResultColumn;
  rows: ResultRow[];
  chart: ChartType;
  extraMetrics: number;
  onDrill?: (dimIndex: number, key: string) => void;
}) {
  // X o'qi — vaqt kesimi (bo'lsa), seriyalar — ikkinchisi
  const xi = dims[0].time || !dims[1].time ? 0 : 1;
  const si = 1 - xi;
  const xDim = dims[xi];
  const sDim = dims[si];
  const fmt = (v: number) => fmtUnit(v, metric.unit);
  // Bo'sh katak: yig'indi ko'rsatkichlarda — 0 (faollik yo'q), foiz va o'rtachada — ma'lumot yo'q
  const zeroFill = xDim.time && metric.unit !== "percent" && !metric.id.startsWith("avg_");

  const { xs, series, cell, hidden } = useMemo(() => {
    const cell = new Map<string, number | null>();
    const xMap = new Map<string, { label: string; total: number }>();
    const sMap = new Map<string, { label: string; total: number }>();
    rows.forEach((r) => {
      const xk = r.dims[xi].key;
      const sk = r.dims[si].key;
      const v = r.values[0];
      cell.set(`${xk}\u001f${sk}`, v);
      const xe = xMap.get(xk) ?? { label: r.dims[xi].label, total: 0 };
      xe.total += Math.abs(v ?? 0);
      xMap.set(xk, xe);
      const se = sMap.get(sk) ?? { label: r.dims[si].label, total: 0 };
      se.total += Math.abs(v ?? 0);
      sMap.set(sk, se);
    });
    const xs = [...xMap.entries()].sort((a, b) => (xDim.time ? numericKey(a[0], b[0]) : b[1].total - a[1].total));
    const sortedS = [...sMap.entries()].sort((a, b) => (sDim.time && chart === "heatmap" ? numericKey(a[0], b[0]) : b[1].total - a[1].total));
    const limit = chart === "heatmap" ? 40 : MAX_SERIES;
    return { xs, series: sortedS.slice(0, limit), cell, hidden: Math.max(0, sortedS.length - limit) };
  }, [rows, xi, si, xDim.time, sDim.time, chart]);

  const note = (
    <p className="muted small" style={{ marginTop: 8 }}>
      {hidden > 0 && `«${sDim.label}» bo'yicha eng katta ${series.length} tasi ko'rsatildi (yana ${fmtNumber(hidden)} ta — jadvalda). `}
      {extraMetrics > 0 && `Grafikda faqat «${metric.label}»; qolgan ko'rsatkichlar jadvalda.`}
    </p>
  );

  if (chart === "heatmap") {
    return (
      <>
        <Heatmap
          cols={xs.map(([k, v]) => ({ key: k, label: shortLabel(xDim.id, k, v.label) }))}
          rows={series.map(([k, v]) => ({ key: k, label: shortLabel(sDim.id, k, v.label) }))}
          value={(row, col) => cell.get(`${col}\u001f${row}`) ?? null}
          format={fmt}
        />
        {note}
      </>
    );
  }

  const x: XPoint[] = xs.map(([k, v]) => ({ key: k, label: shortLabel(xDim.id, k, v.label), title: longLabel(xDim.id, k, v.label) }));
  const ser = series.map(([k, v], i) => ({
    key: k,
    label: shortLabel(sDim.id, k, v.label),
    color: SERIES[i],
    values: xs.map(([xk]) => cell.get(`${xk}\u001f${k}`) ?? (zeroFill ? 0 : null)),
  }));

  if (chart === "bar") {
    return (
      <>
        <GroupedBars
          groups={xs.slice(0, 30).map(([k, v]) => ({ key: k, label: v.label, values: series.map(([sk]) => cell.get(`${k}\u001f${sk}`) ?? null) }))}
          series={ser.map(({ key, label, color }) => ({ key, label, color }))}
          format={fmt}
          onSelect={onDrill ? (key) => onDrill(xi, key) : undefined}
        />
        {note}
      </>
    );
  }
  if (chart === "column") {
    return (
      <>
        <Columns x={x} series={ser} format={fmt} yLabel={UNIT_LABEL[metric.unit ?? "count"]} />
        {note}
      </>
    );
  }
  return (
    <>
      <LineChart x={x} series={ser} format={fmt} yLabel={UNIT_LABEL[metric.unit ?? "count"]} />
      {note}
    </>
  );
}

/** Natija jadvali: ustun sarlavhasini bosing — saralash (brauzerda, server tartibini o'zgartirmaydi). */
export function ResultTable({ result, maxRows = 500 }: { result: AnalyticsResult; maxRows?: number }) {
  const [sort, setSort] = useState<{ col: number; desc: boolean } | null>(null);
  const nd = result.columns.filter((c) => c.kind === "dimension").length;
  const rows = useMemo(() => {
    if (!sort) return result.rows;
    const get = (r: ResultRow) => (sort.col < nd ? r.dims[sort.col].key : r.values[sort.col - nd]);
    return [...result.rows].sort((a, b) => {
      const x = get(a);
      const y = get(b);
      if (x === null) return 1;
      if (y === null) return -1;
      const c = typeof x === "number" && typeof y === "number" ? x - y : numericKey(String(x), String(y));
      return sort.desc ? -c : c;
    });
  }, [result.rows, sort, nd]);

  return (
    <div className="table-wrap tall">
      <table className="table table--dense">
        <thead>
          <tr>
            {result.columns.map((c, i) => (
              <th key={c.id} className={c.kind === "metric" ? "num" : undefined} aria-sort={sort?.col === i ? (sort.desc ? "descending" : "ascending") : undefined}>
                <button className={sort?.col === i ? "sort active" : "sort"} onClick={() => setSort((s) => ({ col: i, desc: s?.col === i ? !s.desc : c.kind === "metric" }))}>
                  {c.label}
                  {sort?.col === i && <span aria-hidden="true">{sort.desc ? "↓" : "↑"}</span>}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.slice(0, maxRows).map((r, ri) => (
            <tr key={ri}>
              {r.dims.map((d, i) => (
                <td key={i}>{longLabel(result.columns[i].id, d.key, d.label)}</td>
              ))}
              {r.values.map((v, i) => (
                <td key={i} className="num">
                  {fmtUnit(v, result.columns[nd + i].unit)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {rows.length > maxRows && <p className="muted small">Birinchi {maxRows} ta qator ko'rsatildi; to'liq ro'yxat — CSV'da.</p>}
    </div>
  );
}
