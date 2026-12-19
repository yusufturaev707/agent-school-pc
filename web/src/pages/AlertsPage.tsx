import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { api, qs } from "../api/client";
import type { AlertsReport } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { BarList } from "../components/charts/BarList";
import { Columns } from "../components/charts/Columns";
import { SERIES } from "../components/charts/palette";
import { RegionMap } from "../components/charts/RegionMap";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { RangePicker } from "../components/RangePicker";
import { Kpi, Segmented, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { rangeQuery, useRange } from "../hooks/useRange";
import { downloadCsv } from "../lib/csv";
import { fmtDateTime, fmtDayShort, fmtNumber, isoDay } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL } from "../lib/labels";
import { addDays } from "../lib/range";

const CATEGORIES = ["hardware", "tamper", "update"] as const;

/**
 * Ogohlantirishlar: hardware o'zgarishi, himoyani buzishga urinish va yangilanish xatolari.
 * Davr bo'yicha dinamika, turlari, hududlar va oxirgi hodisalar ("hal qilindi" belgilash bilan).
 */
export function AlertsPage() {
  const user = useUser();
  const navigate = useNavigate();
  const [range, setRange] = useRange("30d");
  const [onlyOpen, setOnlyOpen] = useState<"all" | "open">("all");
  const [toast, showToast] = useToast();
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));
  const openFilter = onlyOpen === "open";

  const report = useApi<AlertsReport>(`/api/stats/alerts${qs({ ...rangeQuery(range), only_open: openFilter || undefined })}`);
  useReloadOnLive(report.reload);
  const totals = useAnalytics({ metrics: ["alerts", "open_alerts", "alert_devices"], from, to });
  const trend = useAnalytics({ metrics: [openFilter ? "open_alerts" : "alerts"], dimensions: ["day", "alert_category"], from, to, limit: 5000 });
  const byRegion = useAnalytics(
    user.role === "republic" ? { metrics: [openFilter ? "open_alerts" : "alerts"], dimensions: ["region"], from, to } : { metrics: [openFilter ? "open_alerts" : "alerts"], dimensions: ["school"], from, to, limit: 10 },
  );

  usePageMeta({ title: "Ogohlantirishlar", crumbs: [{ label: "Nazorat" }] });

  const tv = totals.data?.rows[0]?.values ?? [];
  // Kunlar × toifa -> qatlamli ustunlar
  const days = [...new Set((trend.data?.rows ?? []).map((r) => r.dims[0].key))].sort();
  const cell = new Map((trend.data?.rows ?? []).map((r) => [`${r.dims[0].key}|${r.dims[1].key}`, r.values[0] ?? 0]));

  const resolve = async (deviceId: string, alertId: number) => {
    try {
      await api(`/api/devices/${deviceId}/alerts/${alertId}/resolve`, { method: "POST" });
      showToast("Ko'rib chiqilgan deb belgilandi");
      report.reload();
    } catch (e) {
      showToast((e as Error).message);
    }
  };

  const latest = report.data?.latest ?? [];
  return (
    <>
      <div className="page-head">
        <p>Kompyuter ichidagi qismlar almashtirilsa, agent to'xtatilsa yoki yangilanish muvaffaqiyatsiz bo'lsa — shu yerda ko'rinadi.</p>
        <div className="toolbar">
          <Segmented
            value={onlyOpen}
            options={[
              { key: "all", label: "Hammasi" },
              { key: "open", label: "Faqat ochiq" },
            ]}
            onChange={setOnlyOpen}
            label="Holat"
          />
          <RangePicker value={range.key} onChange={setRange} />
        </div>
      </div>

      <div className="kpis">
        <Kpi icon="alert" tone="error" label="Ogohlantirishlar" value={tv.length ? fmtNumber(tv[0] ?? 0) : "—"} note="tanlangan davrda" loading={totals.loading} />
        <Kpi icon="bell" tone="warning" label="Hal qilinmagan" value={tv.length ? fmtNumber(tv[1] ?? 0) : "—"} note="ko'rib chiqilishi kerak" loading={totals.loading} />
        <Kpi icon="monitor" tone="neutral" label="Kompyuterlar" value={tv.length ? fmtNumber(tv[2] ?? 0) : "—"} note="kamida bitta ogohlantirish bilan" loading={totals.loading} />
      </div>

      <Card
        title="Kunlar bo'yicha"
        subtitle="Toifalar kesimida"
        loading={trend.loading}
        error={trend.error}
        empty={days.length === 0}
        table={
          <table className="table table--dense">
            <thead>
              <tr>
                <th>Kun</th>
                {CATEGORIES.map((c) => (
                  <th key={c} className="num">
                    {CATEGORY_LABEL[c]}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {days.map((d) => (
                <tr key={d}>
                  <td>{d.split("-").reverse().join(".")}</td>
                  {CATEGORIES.map((c) => (
                    <td key={c} className="num">
                      {fmtNumber(cell.get(`${d}|${c}`) ?? 0)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        }
      >
        <Columns
          x={days.map((d) => ({ key: d, label: fmtDayShort(d), title: d.split("-").reverse().join(".") }))}
          series={CATEGORIES.map((c, i) => ({ key: c, label: CATEGORY_LABEL[c], color: SERIES[i], values: days.map((d) => cell.get(`${d}|${c}`) ?? null) }))}
          format={fmtNumber}
          height={240}
        />
      </Card>

      <div className="grid-2">
        <Card title="Turlari bo'yicha" subtitle="Eng ko'p uchraydiganlari" loading={report.loading} error={report.error} empty={!report.data?.by_kind.length}>
          <BarList
            items={(report.data?.by_kind ?? []).map((a) => ({
              key: `${a.category}-${a.kind}`,
              label: ALERT_LABEL[a.kind] ?? a.kind,
              value: a.n,
              extra: CATEGORY_LABEL[a.category] ?? a.category,
            }))}
            format={fmtNumber}
          />
        </Card>
        <Card
          title={user.role === "republic" ? "Hududlar bo'yicha" : "Maktablar bo'yicha"}
          subtitle={user.role === "republic" ? "Hududni bosing — o'sha hudud ko'rinishi" : "Eng ko'p ogohlantirishli 10 ta maktab"}
          loading={byRegion.loading}
          error={byRegion.error}
          empty={!byRegion.data?.rows.length}
        >
          {user.role === "republic" ? (
            <RegionMap
              data={(byRegion.data?.rows ?? []).map((r) => ({ code: r.dims[0].meta ?? "", id: r.dims[0].key, name: r.dims[0].label, value: r.values[0] }))}
              format={fmtNumber}
              onSelect={(id) => navigate(`/explore${qs({ level: "region", id })}`)}
            />
          ) : (
            <BarList items={(byRegion.data?.rows ?? []).map((r) => ({ key: r.dims[0].key, label: r.dims[0].label, value: r.values[0] ?? 0 }))} format={fmtNumber} />
          )}
        </Card>
      </div>

      <Card
        title="Oxirgi hodisalar"
        subtitle={`${fmtNumber(latest.length)} ta (eng yangilari)`}
        loading={report.loading}
        error={report.error}
        empty={latest.length === 0}
        actions={
          <button
            className="btn-ghost btn-sm"
            onClick={() =>
              downloadCsv(
                `ogohlantirishlar ${from} - ${to}.csv`,
                ["Vaqt", "Kompyuter", "Maktab", "Toifa", "Hodisa", "Holat"],
                latest.map((a) => [fmtDateTime(a.occurred_at), a.hostname ?? "", a.school_name ?? "", CATEGORY_LABEL[a.category] ?? a.category, ALERT_LABEL[a.kind] ?? a.kind, a.resolved_at ? "Ko'rib chiqilgan" : "Ochiq"]),
              )
            }
          >
            <Ic name="download" size="xs" /> CSV
          </button>
        }
      >
        <div className="table-wrap tall">
          <table className="table">
            <thead>
              <tr>
                <th>Vaqt</th>
                <th>Kompyuter</th>
                <th>Maktab</th>
                <th>Hodisa</th>
                <th>Holat</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {latest.map((a) => (
                <tr key={a.id}>
                  <td className="num">{fmtDateTime(a.occurred_at)}</td>
                  <td>
                    <Link to={`/devices/${a.device_id}`}>
                      <b>{a.hostname}</b>
                    </Link>
                  </td>
                  <td>{a.school_name}</td>
                  <td>
                    {ALERT_LABEL[a.kind] ?? a.kind}
                    <div className="sub">{CATEGORY_LABEL[a.category] ?? a.category}</div>
                  </td>
                  <td>{a.resolved_at ? <span className="chip">Ko'rib chiqilgan</span> : <span className="chip chip--error">Ochiq</span>}</td>
                  <td className="num">
                    {!a.resolved_at && a.device_id && (
                      <button className="text-btn" onClick={() => resolve(a.device_id!, a.id)}>
                        <Ic name="check" size="xs" /> Hal qilindi
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
      {toast}
    </>
  );
}
