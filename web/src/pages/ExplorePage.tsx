import { lazy, Suspense, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import type { Level, NodeInfo, Summary } from "../api/types";
import { useCan } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { SplitBar } from "../components/charts/SplitBar";
import { DeviceTable } from "../components/DeviceTable";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { RangePicker } from "../components/RangePicker";
import { Legend, STATUS_META } from "../components/Status";
import { Segmented, Stat } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { rangeQuery, useRange } from "../hooks/useRange";
import { downloadCsv } from "../lib/csv";
import { fmtDuration, fmtNumber, fmtPercent, isoDay } from "../lib/format";
import { addDays } from "../lib/range";

// MapLibre faqat xarita ko'rinadigan bo'lganda yuklanadi
const GeoMap = lazy(() => import("../components/map/GeoMap"));

const CHILD_TITLE: Record<Level, string> = { republic: "", region: "Viloyatlar", district: "Tumanlar", school: "Maktablar" };

type MapMetric = "online_pct" | "devices" | "avg_uptime_hours" | "alerts";
const MAP_METRICS: { key: MapMetric; label: string; unit: string }[] = [
  { key: "online_pct", label: "Onlayn %", unit: "percent" },
  { key: "devices", label: "Kompyuterlar", unit: "count" },
  { key: "avg_uptime_hours", label: "Ish vaqti", unit: "hours" },
  { key: "alerts", label: "Ogohlantirish", unit: "count" },
];
// Xarita afsonasida to'liq nom
const METRIC_TITLE: Record<MapMetric, string> = {
  online_pct: "Onlayn ulushi",
  devices: "Kompyuterlar soni",
  avg_uptime_hours: "O'rtacha ish vaqti (kuniga)",
  alerts: "Ogohlantirishlar",
};

/**
 * Tuzilma bo'yicha ko'rish: respublika -> viloyat -> tuman -> maktab -> kompyuterlar.
 * Har pog'onada: umumiy raqamlar, (respublikada) xarita va bola tugunlar jadvali.
 */
export function ExplorePage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const canDevices = useCan()("devices.view");
  const [range, setRange] = useRange("7d");
  const scope = { level: params.get("level"), id: params.get("id") };
  const q = qs({ ...scope, ...rangeQuery(range) });

  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs(scope)}`);
  const summary = useApi<Summary>(`/api/stats/summary${q}`);
  useReloadOnLive(summary.reload);

  // Daraja va raqam bir javobdan olinadi: manzilda ko'rsatilmagan bo'lsa (viloyat yoki tuman xodimi
  // menyudan kirganda) server o'z hududini qaytaradi — xaritaga ham aynan shu tugun kerak
  const level = node.data?.level;
  const nodeId = node.data?.id ?? null;
  const [mapMetric, setMapMetric] = useState<MapMetric>("online_pct");
  const [mapMode, setMapMode] = useState<"2d" | "3d">("2d");
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));

  usePageMeta({
    title: node.data?.name ?? "Tuzilma",
    crumbs: (node.data?.path ?? []).slice(0, -1).map((p) => ({ label: p.name, to: `/explore${qs({ level: p.level, id: p.id, range: range.key })}` })),
  });

  const t = summary.data?.totals;
  const open = (id: number) => navigate(`/explore${qs({ level: summary.data!.child_level, id, range: range.key })}`);
  const mm = MAP_METRICS.find((m) => m.key === mapMetric)!;

  return (
    <>
      <div className="page-head">
        <p>
          {level === "school"
            ? "Maktabdagi kompyuterlar ro'yxati va holati."
            : "Qatorni bosing — bir pog'ona ichkariga kirasiz. Yuqoridagi yo'l orqali orqaga qaytish mumkin."}
        </p>
        <div className="toolbar">
          <RangePicker value={range.key} onChange={setRange} />
        </div>
      </div>

      {summary.error && <p className="error">{summary.error}</p>}
      {t && (
        <div className={summary.loading ? "stat-strip is-loading" : "stat-strip"}>
          <Stat label="Kompyuterlar" value={fmtNumber(t.total)} sub={`${fmtNumber(t.broken)} tasi nosoz`} />
          <Stat label="Onlayn" value={fmtNumber(t.online)} sub={fmtPercent(t.percent.online)} color={STATUS_META.online.color} />
          <Stat label="Aloqa yo'q" value={fmtNumber(t.no_connection)} sub={fmtPercent(t.percent.no_connection)} color={STATUS_META.no_connection.color} />
          <Stat label="O'chiq" value={fmtNumber(t.offline)} sub={fmtPercent(t.percent.offline)} color={STATUS_META.offline.color} />
          <Stat label="Davrda yoqilgan" value={fmtPercent(t.percent.active)} sub={`${fmtNumber(t.inactive)} tasi yoqilmagan`} />
          <Stat label="O'rtacha ish vaqti" value={fmtDuration(t.avg_uptime_seconds_per_day)} sub="kuniga" />
          <Stat label="Ogohlantirish" value={fmtNumber(t.alerts)} sub="davrda" />
        </div>
      )}

      {level && (
        <Card
          title={level === "republic" ? "Hududlar xaritasi" : level === "school" ? "Maktab xaritada" : `${node.data?.name ?? ""} xaritada`}
          subtitle={level === "school" ? "Kompyuterlar maktab nuqtasi atrofida ko'rsatiladi" : "Hududni bosing — ichkariga. Kattalashtirish: Ctrl + g'ildirak"}
          actions={
            <>
              <Segmented small value={mapMetric} options={MAP_METRICS} onChange={setMapMetric} label="Xarita ko'rsatkichi" />
              <Segmented
                small
                value={mapMode}
                options={[
                  { key: "2d", label: "2D" },
                  { key: "3d", label: "3D" },
                ]}
                onChange={setMapMode}
                label="2D yoki 3D"
              />
              <Link
                className="btn-ghost btn btn-sm"
                to={`/map${qs({ level: level === "republic" ? undefined : level, id: nodeId, metric: mapMetric, mode: mapMode === "3d" ? "3d" : undefined, range: range.key })}`}
              >
                <Ic name="external" size="xs" /> To'liq xarita
              </Link>
            </>
          }
        >
          <Suspense fallback={<div className="geomap geomap--embed geomap--loading">Xarita yuklanmoqda…</div>}>
            <GeoMap
              className="geomap--embed"
              embedded
              focus={{ level, id: nodeId }}
              metric={{ id: mm.key, label: METRIC_TITLE[mm.key], unit: mm.unit }}
              from={from}
              to={to}
              mode={mapMode}
              layers={{ districts: level !== "republic", schools: level === "district" || level === "school", devices: level === "school" }}
              onSelect={(s) => {
                if (!s) return;
                if (s.kind === "region") navigate(`/explore${qs({ level: "region", id: s.id, range: range.key })}`);
                else if (s.kind === "district") navigate(`/explore${qs({ level: "district", id: s.id, range: range.key })}`);
                else if (s.kind === "school") navigate(`/explore${qs({ level: "school", id: s.school.id, range: range.key })}`);
                else navigate(`/devices/${s.device.id}`);
              }}
            />
          </Suspense>
        </Card>
      )}

      {summary.data && summary.data.children.length > 0 && summary.data.child_level && (
        <ChildrenTable summary={summary.data} loading={summary.loading} onOpen={open} title={node.data?.name ?? ""} />
      )}

      {level === "school" && canDevices && (
        <Card title="Maktab kompyuterlari" subtitle="Holat ustuni jonli yangilanadi">
          <DeviceTable filter={scope} />
        </Card>
      )}
    </>
  );
}

type SortKey = "name" | "total" | "n_online" | "n_no_connection" | "n_offline" | "online" | "active" | "uptime" | "alerts" | "broken";

/** Bola tugunlar jadvali: har qatorda holat taqsimoti. Qator bosilsa — bir pog'ona pastga. */
function ChildrenTable({ summary, loading, onOpen, title }: { summary: Summary; loading: boolean; onOpen: (id: number) => void; title: string }) {
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "online", desc: true });
  const [filter, setFilter] = useState("");
  const rows = useMemo(() => {
    const value = (c: Summary["children"][number]): number | string =>
      ({
        name: c.name,
        total: c.total,
        n_online: c.online,
        n_no_connection: c.no_connection,
        n_offline: c.offline,
        online: c.percent.online,
        active: c.percent.active,
        uptime: c.avg_uptime_seconds_per_day,
        alerts: c.alerts,
        broken: c.broken,
      })[sort.key];
    const term = filter.trim().toLowerCase();
    return summary.children
      .filter((c) => !term || c.name.toLowerCase().includes(term))
      .sort((a, b) => {
        const va = value(a);
        const vb = value(b);
        const c = typeof va === "string" ? va.localeCompare(vb as string, "uz") : (va as number) - (vb as number);
        return sort.desc ? -c : c;
      });
  }, [summary.children, sort, filter]);

  const th = (key: SortKey, label: string, num = true) => (
    <th className={num ? "num" : undefined} aria-sort={sort.key === key ? (sort.desc ? "descending" : "ascending") : undefined}>
      <button className={sort.key === key ? "sort active" : "sort"} onClick={() => setSort((s) => ({ key, desc: s.key === key ? !s.desc : key !== "name" }))}>
        {label}
        {sort.key === key && <span aria-hidden="true">{sort.desc ? "↓" : "↑"}</span>}
      </button>
    </th>
  );

  const exportCsv = () =>
    downloadCsv(
      `${title || "hisobot"} - ${CHILD_TITLE[summary.child_level!].toLowerCase()}.csv`,
      ["Nomi", "Kompyuterlar", "Onlayn", "Aloqa yo'q", "O'chiq", "Onlayn %", "Davrda yoqilgan %", "O'rtacha ish vaqti (soat/kun)", "Ogohlantirish", "Nosoz"],
      rows.map((c) => [
        c.name,
        c.total,
        c.online,
        c.no_connection,
        c.offline,
        c.percent.online,
        c.percent.active,
        Math.round((c.avg_uptime_seconds_per_day / 3600) * 10) / 10,
        c.alerts,
        c.broken,
      ]),
    );

  return (
    <Card
      title={CHILD_TITLE[summary.child_level!]}
      subtitle={`${fmtNumber(summary.children.length)} ta · qatorni bosing — ichkariga kirish`}
      loading={loading}
      actions={
        <>
          <input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Nomi bo'yicha…"
            aria-label="Nomi bo'yicha qidirish"
            style={{ minHeight: 36, width: 180 }}
          />
          <button className="btn-ghost btn-sm" onClick={exportCsv}>
            <Ic name="download" size="xs" /> CSV
          </button>
        </>
      }
    >
      <Legend items={[STATUS_META.online, STATUS_META.no_connection, STATUS_META.offline]} />
      <div className="table-wrap tall">
        <table className="table table--compact">
          <thead>
            <tr>
              {th("name", "Nomi", false)}
              {th("total", "Kompyuterlar")}
              <th className="split-col">Hozirgi holat</th>
              {th("n_online", "Onlayn")}
              {th("n_no_connection", "Aloqa yo'q")}
              {th("n_offline", "O'chiq")}
              {th("online", "Onlayn %")}
              {th("active", "Davrda yoqilgan")}
              {th("uptime", "O'rtacha ish vaqti")}
              {th("alerts", "Ogohl.")}
              {th("broken", "Nosoz")}
            </tr>
          </thead>
          <tbody>
            {rows.map((c) => (
              <tr key={c.id} className="clickable" onClick={() => onOpen(c.id)} tabIndex={0} onKeyDown={(e) => e.key === "Enter" && onOpen(c.id)}>
                <td className="link-text">
                  <b>{c.name}</b>
                </td>
                <td className="num">{fmtNumber(c.total)}</td>
                <td className="split-col" onClick={(e) => e.stopPropagation()}>
                  <SplitBar
                    parts={(["online", "no_connection", "offline"] as const).map((s) => ({
                      key: s,
                      label: STATUS_META[s].label,
                      value: c[s],
                      color: STATUS_META[s].color,
                    }))}
                  />
                </td>
                <td className="num">{fmtNumber(c.online)}</td>
                <td className="num">{fmtNumber(c.no_connection)}</td>
                <td className="num">{fmtNumber(c.offline)}</td>
                <td className="num">{fmtPercent(c.percent.online)}</td>
                <td className="num">{fmtPercent(c.percent.active)}</td>
                <td className="num">{fmtDuration(c.avg_uptime_seconds_per_day)}</td>
                <td className="num">{c.alerts ? fmtNumber(c.alerts) : "—"}</td>
                <td className="num">{c.broken ? fmtNumber(c.broken) : "—"}</td>
              </tr>
            ))}
            {rows.length === 0 && (
              <tr>
                <td colSpan={11} className="empty">
                  Hech narsa topilmadi
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </Card>
  );
}
