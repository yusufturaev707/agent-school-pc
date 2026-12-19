import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useAnalytics, useCatalog, type Catalog } from "../../api/analytics";
import { Card } from "../../components/Card";
import { Ic } from "../../components/Icon";
import { usePageMeta } from "../../components/PageMeta";
import { Segmented, useToast } from "../../components/ui";
import { downloadCsv } from "../../lib/csv";
import { fmtNumber } from "../../lib/format";
import { RANGE_PRESETS, type RangeKey } from "../../lib/range";
import { FilterEditor, groupBy } from "./FilterEditor";
import { PRESETS, type Preset } from "./presets";
import { CHART_LABEL, chartOptions, longLabel, ReportChart, ResultTable } from "./ReportChart";
import {
  allowedDims,
  decodeReport,
  DRILL,
  EMPTY_REPORT,
  encodeReport,
  MAX_METRICS,
  metricAllowed,
  reportTitle,
  sanitize,
  toRequest,
  type ChartType,
  type Report,
} from "./report";

const SAVED_KEY = "school-agent.reports";

interface SavedReport {
  id: string;
  name: string;
  report: Report;
}

function loadSaved(): SavedReport[] {
  try {
    return JSON.parse(localStorage.getItem(SAVED_KEY) ?? "[]") as SavedReport[];
  } catch {
    return [];
  }
}

/**
 * Tahlil — hisobot konstruktori. Istalgan ko'rsatkichni istalgan kesimda, filtr va davr bilan:
 *   1) ko'rsatkich(lar)ni tanlang (masalan, "Onlayn ulushi");
 *   2) kesim(lar)ni tanlang (masalan, "Hudud" yoki "Kun" × "Dastur");
 *   3) filtr va davrni belgilang — natija darhol chiqadi.
 * Holat URL'da saqlanadi: havolani nusxalab yuborish mumkin. Hisobotni saqlab qo'yish ham mumkin.
 */
export function AnalyticsPage() {
  const catalog = useCatalog();
  const [params, setParams] = useSearchParams();
  const [toast, showToast] = useToast();
  const [saved, setSaved] = useState<SavedReport[]>(loadSaved);

  // URL -> hisobot (?r=JSON yoki ?preset=id)
  const report: Report = useMemo(() => {
    const fromUrl = decodeReport(params.get("r"));
    if (fromUrl) return fromUrl;
    const preset = PRESETS.find((p) => p.id === params.get("preset"));
    return preset ? { ...EMPTY_REPORT, ...preset.report } : EMPTY_REPORT;
  }, [params]);

  const setReport = useCallback(
    (next: Report) => {
      const clean = catalog ? sanitize(catalog, next) : next;
      setParams(clean.metrics.length ? { r: encodeReport(clean) } : {}, { replace: true });
    },
    [catalog, setParams],
  );
  const patch = (p: Partial<Report>) => setReport({ ...report, ...p });

  const req = toRequest(report);
  const result = useAnalytics(req);
  const title = catalog && report.metrics.length ? reportTitle(catalog, report) : "Hisobot konstruktori";

  usePageMeta({ title: "Tahlil", crumbs: [{ label: "Hisobot konstruktori" }] });

  useEffect(() => localStorage.setItem(SAVED_KEY, JSON.stringify(saved)), [saved]);

  if (!catalog) return <p className="muted">Katalog yuklanmoqda…</p>;

  const options = chartOptions(report, result.data, catalog);
  const chart: ChartType = report.chart === "auto" || !options.includes(report.chart) ? options[0] : report.chart;
  const snapshotOnly = report.metrics.length > 0 && report.metrics.every((id) => catalog.sources.find((s) => s.id === catalog.metrics.find((m) => m.id === id)?.source)?.snapshot);

  const drill = (dimIndex: number, key: string) => {
    const dim = report.dims[dimIndex];
    const next = DRILL[dim];
    if (!next) return;
    const dims = [...report.dims];
    dims[dimIndex] = next;
    setReport({ ...report, dims, filters: { ...report.filters, [dim]: [key] }, chart: report.chart === "map" ? "bar" : report.chart });
    showToast("Bir pog'ona ichkariga o'tildi — filtr qo'shildi");
  };

  const exportCsv = () => {
    const res = result.data;
    if (!res) return;
    downloadCsv(
      `${title}.csv`,
      res.columns.map((c) => c.label),
      res.rows.map((r) => [...r.dims.map((d, i) => longLabel(res.columns[i].id, d.key, d.label)), ...r.values]),
    );
  };

  const copyLink = async () => {
    try {
      await navigator.clipboard.writeText(window.location.href);
      showToast("Havola nusxalandi");
    } catch {
      showToast("Nusxalab bo'lmadi — manzil satridan oling");
    }
  };

  const save = () => {
    const name = window.prompt("Hisobot nomi:", title);
    if (!name) return;
    setSaved((s) => [{ id: String(Date.now()), name, report }, ...s].slice(0, 30));
    showToast("Hisobot saqlandi (shu brauzerda)");
  };

  const openPreset = (p: Preset) => setReport({ ...EMPTY_REPORT, ...p.report });

  return (
    <div className="builder">
      <Builder catalog={catalog} report={report} patch={patch} setReport={setReport} snapshotOnly={snapshotOnly} saved={saved} setSaved={setSaved} />

      <div className="stack" style={{ gap: 20, minWidth: 0 }}>
        {report.metrics.length === 0 ? (
          <>
            <section className="card card--tonal">
              <div className="card-head">
                <div>
                  <h2>Istalgan ma'lumotni istalgan kesimda ko'ring</h2>
                  <p>Chapdan ko'rsatkich va kesimni tanlang yoki quyidagi tayyor hisobotlardan boshlang — keyin istalgancha o'zgartirasiz.</p>
                </div>
              </div>
            </section>
            <div className="preset-grid">
              {PRESETS.map((p) => (
                <button key={p.id} className="preset" onClick={() => openPreset(p)}>
                  <span className="kpi__icon tone-primary">
                    <Ic name={p.icon} size="s" />
                  </span>
                  <span>
                    <b>{p.title}</b>
                    <small>{p.desc}</small>
                  </span>
                </button>
              ))}
            </div>
          </>
        ) : (
          <>
            <Card
              title={title}
              subtitle={
                <span className="result-meta">
                  {result.data && (
                    <>
                      <span>{fmtNumber(result.data.total)} ta qator</span>
                      {result.data.from && (
                        <span>
                          {longLabel("day", result.data.from, "")} – {longLabel("day", result.data.to ?? "", "")}
                        </span>
                      )}
                      {snapshotOnly && <span>hozirgi holat</span>}
                      <span>{result.data.took_ms} ms</span>
                    </>
                  )}
                </span>
              }
              loading={result.loading}
              error={result.error}
              actions={
                <>
                  <Segmented small value={chart} options={options.map((o) => ({ key: o, label: CHART_LABEL[o] }))} onChange={(c) => patch({ chart: c })} label="Grafik turi" />
                  <button className="icon-btn" onClick={exportCsv} title="CSV yuklab olish" aria-label="CSV yuklab olish" disabled={!result.data}>
                    <Ic name="download" size="s" />
                  </button>
                  <button className="icon-btn" onClick={copyLink} title="Havolani nusxalash" aria-label="Havolani nusxalash">
                    <Ic name="link" size="s" />
                  </button>
                  <button className="icon-btn" onClick={save} title="Saqlash" aria-label="Hisobotni saqlash">
                    <Ic name="star" size="s" />
                  </button>
                </>
              }
            >
              {result.data?.truncated && <p className="small" style={{ color: "var(--on-warning-container)", background: "var(--warning-soft)", padding: "8px 12px", borderRadius: 10 }}>Guruhlar juda ko'p — natija qisqartirildi. Filtr qo'shing yoki davrni qisqartiring.</p>}
              {result.data && <ReportChart result={result.data} catalog={catalog} chart={chart} onDrill={report.dims.some((d) => DRILL[d]) ? drill : undefined} />}
              {!result.data && !result.error && <p className="muted empty">Hisoblanmoqda…</p>}
              {report.dims.some((d) => DRILL[d]) && result.data && chart !== "table" && <p className="muted small">Hudud yoki tumanni bosing — bir pog'ona ichkariga (tuman, maktab) o'tasiz.</p>}
            </Card>
            {result.data && result.data.rows.length > 0 && (
              <Card title="Jadval" subtitle={result.data.total > result.data.rows.length ? `${fmtNumber(result.data.rows.length)} / ${fmtNumber(result.data.total)} ta qator (limit)` : "Ustun nomini bosing — saralash"}>
                <ResultTable result={result.data} />
              </Card>
            )}
          </>
        )}
      </div>
      {toast}
    </div>
  );
}

/** Chap panel: ko'rsatkichlar, kesimlar, filtrlar, davr, saralash va saqlangan hisobotlar. */
function Builder({
  catalog,
  report,
  patch,
  setReport,
  snapshotOnly,
  saved,
  setSaved,
}: {
  catalog: Catalog;
  report: Report;
  patch: (p: Partial<Report>) => void;
  setReport: (r: Report) => void;
  snapshotOnly: boolean;
  saved: SavedReport[];
  setSaved: (fn: (s: SavedReport[]) => SavedReport[]) => void;
}) {
  const [metricTerm, setMetricTerm] = useState("");
  const dims = allowedDims(catalog, report.metrics);
  const columns = [...report.dims.map((id) => catalog.dimensions.find((d) => d.id === id)), ...report.metrics.map((id) => catalog.metrics.find((m) => m.id === id))].filter(Boolean) as { id: string; label: string }[];

  const toggleMetric = (id: string) => {
    const has = report.metrics.includes(id);
    if (!has && report.metrics.length >= MAX_METRICS) return;
    patch({ metrics: has ? report.metrics.filter((m) => m !== id) : [...report.metrics, id] });
  };
  const setDim = (i: number, id: string) => {
    const next = [...report.dims];
    if (id) next[i] = id;
    else next.splice(i, 1);
    patch({ dims: next.filter((d, j) => d && next.indexOf(d) === j) });
  };

  const term = metricTerm.trim().toLowerCase();
  const metricsBySource = catalog.sources
    .map((s) => ({ source: s, items: catalog.metrics.filter((m) => m.source === s.id && (!term || m.label.toLowerCase().includes(term))) }))
    .filter((g) => g.items.length);

  return (
    <aside className="builder__side" aria-label="Hisobot sozlamalari">
      <section className="builder__section">
        <h3>
          1. Ko'rsatkichlar <span className="muted">{report.metrics.length}/{MAX_METRICS}</span>
        </h3>
        {report.metrics.length > 0 && (
          <div className="picked">
            {report.metrics.map((id) => (
              <button key={id} className="input-chip" onClick={() => toggleMetric(id)} title="Olib tashlash">
                <span>{catalog.metrics.find((m) => m.id === id)?.label ?? id}</span> <Ic name="close" size="xs" />
              </button>
            ))}
          </div>
        )}
        <input type="search" value={metricTerm} onChange={(e) => setMetricTerm(e.target.value)} placeholder="Ko'rsatkich qidirish…" aria-label="Ko'rsatkich qidirish" />
        <div className="metric-list">
          {metricsBySource.map(({ source, items }) => (
            <div key={source.id}>
              <div className="metric-group">{source.label}</div>
              {items.map((m) => {
                const checked = report.metrics.includes(m.id);
                const allowed = checked || (metricAllowed(catalog, m, report) && report.metrics.length < MAX_METRICS);
                return (
                  <label key={m.id} className={allowed ? "check metric-item" : "check metric-item is-disabled"} title={allowed ? m.desc : "Tanlangan kesim yoki filtr bu ko'rsatkichga mos emas"}>
                    <input type="checkbox" checked={checked} disabled={!allowed} onChange={() => toggleMetric(m.id)} />
                    <span>{m.label}</span>
                  </label>
                );
              })}
            </div>
          ))}
        </div>
      </section>

      <section className="builder__section">
        <h3>2. Kesim</h3>
        {[0, 1].map((i) =>
          i === 0 || report.dims.length >= 1 ? (
            <label key={i} className="filter">
              <span>{i === 0 ? "Guruhlash (X o'qi / qatorlar)" : "Ikkinchi kesim (seriyalar)"}</span>
              <select value={report.dims[i] ?? ""} onChange={(e) => setDim(i, e.target.value)} disabled={report.metrics.length === 0}>
                <option value="">{i === 0 ? "— Kesimsiz (jami) —" : "— Yo'q —"}</option>
                {groupBy(dims.filter((d) => d.id === report.dims[i] || !report.dims.includes(d.id))).map(([group, items]) => (
                  <optgroup key={group} label={group}>
                    {items.map((d) => (
                      <option key={d.id} value={d.id}>
                        {d.label}
                        {d.hour ? " (≤31 kun)" : ""}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
            </label>
          ) : null,
        )}
        {report.metrics.length === 0 && <p className="muted small">Avval ko'rsatkich tanlang.</p>}
      </section>

      <section className="builder__section">
        <h3>3. Filtrlar</h3>
        <FilterEditor dims={dims} value={report.filters} onChange={(filters) => patch({ filters })} />
      </section>

      <section className="builder__section">
        <h3>4. Davr</h3>
        {snapshotOnly ? (
          <p className="muted small">Tanlangan ko'rsatkichlar — hozirgi holat; davr ta'sir qilmaydi.</p>
        ) : (
          <>
            <select value={report.range} onChange={(e) => patch({ range: e.target.value as RangeKey | "custom" })} aria-label="Davr">
              {RANGE_PRESETS.map((p) => (
                <option key={p.key} value={p.key}>
                  {p.label}
                </option>
              ))}
              <option value="custom">Boshqa oraliq…</option>
            </select>
            {report.range === "custom" && (
              <div className="row" style={{ gap: 8 }}>
                <label className="filter" style={{ flex: 1 }}>
                  <span>Dan</span>
                  <input type="date" value={report.from ?? ""} onChange={(e) => patch({ from: e.target.value })} />
                </label>
                <label className="filter" style={{ flex: 1 }}>
                  <span>Gacha</span>
                  <input type="date" value={report.to ?? ""} onChange={(e) => patch({ to: e.target.value })} />
                </label>
              </div>
            )}
          </>
        )}
      </section>

      <section className="builder__section">
        <h3>5. Saralash va hajm</h3>
        <div className="row" style={{ gap: 8 }}>
          <select value={report.sort ?? ""} onChange={(e) => patch({ sort: e.target.value || undefined })} aria-label="Saralash ustuni" style={{ flex: 1 }}>
            <option value="">Avtomatik</option>
            {columns.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
          </select>
          <button className="icon-btn" onClick={() => patch({ desc: !(report.desc ?? true) })} title={report.desc === false ? "O'sish tartibida" : "Kamayish tartibida"} aria-label="Tartibni almashtirish">
            <Ic name="sort" size="s" />
          </button>
        </div>
        <select value={report.limit} onChange={(e) => patch({ limit: Number(e.target.value) })} aria-label="Qatorlar soni">
          {[10, 20, 50, 100, 500, 2000, 5000].map((n) => (
            <option key={n} value={n}>
              Ko'pi bilan {fmtNumber(n)} ta qator
            </option>
          ))}
        </select>
        {report.metrics.length > 0 && (
          <button className="text-btn" onClick={() => setReport(EMPTY_REPORT)}>
            <Ic name="refresh" size="xs" /> Boshidan boshlash
          </button>
        )}
      </section>

      <section className="builder__section">
        <h3>Tayyor hisobotlar</h3>
        <select value="" onChange={(e) => {
          const p = PRESETS.find((x) => x.id === e.target.value);
          if (p) setReport({ ...EMPTY_REPORT, ...p.report });
        }} aria-label="Tayyor hisobotlar">
          <option value="">Tanlang…</option>
          {PRESETS.map((p) => (
            <option key={p.id} value={p.id}>
              {p.title}
            </option>
          ))}
        </select>
      </section>

      {saved.length > 0 && (
        <section className="builder__section">
          <h3>Saqlangan hisobotlar</h3>
          {saved.map((s) => (
            <div key={s.id} className="row" style={{ gap: 4 }}>
              <button className="text-btn" style={{ flex: 1, justifyContent: "flex-start", minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }} onClick={() => setReport(s.report)} title={s.name}>
                <Ic name="star" size="xs" /> {s.name}
              </button>
              <button className="icon-btn" style={{ width: 32, height: 32 }} onClick={() => setSaved((list) => list.filter((x) => x.id !== s.id))} aria-label={`${s.name} — o'chirish`}>
                <Ic name="trash" size="xs" />
              </button>
            </div>
          ))}
        </section>
      )}
    </aside>
  );
}
