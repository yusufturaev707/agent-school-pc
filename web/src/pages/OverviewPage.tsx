import { useCallback, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { qs } from "../api/client";
import type { EventItem, Facet, Level, NodeInfo, Overview, SchoolStats, Summary } from "../api/types";
import { useCan, useUser } from "../auth/AuthContext";
import { AppVendorIcon } from "../components/AppIcon";
import { Card } from "../components/Card";
import { BarList } from "../components/charts/BarList";
import { Donut } from "../components/charts/Donut";
import { LineChart } from "../components/charts/LineChart";
import { SERIES } from "../components/charts/palette";
import { RegionMap } from "../components/charts/RegionMap";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { STATUS_META } from "../components/Status";
import { Kpi, Segmented } from "../components/ui";
import { useApi, useRefresh } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { useRange } from "../hooks/useRange";
import { appVendor } from "../lib/brands";
import { downloadCsv } from "../lib/csv";
import { describeEvent } from "../lib/events";
import { fmtAgo, fmtDateTime, fmtDuration, fmtNumber, fmtPercent, fmtTime, fmtUnit, isoDay } from "../lib/format";
import { isOutdatedGen } from "../lib/hardware";
import { ALERT_LABEL } from "../lib/labels";
import { addDays, type RangeKey } from "../lib/range";

// child_level bo'yicha: respublika ichida — viloyatlar (hududlar), viloyat ichida — tumanlar ...
const CHILD_TITLE: Record<Level, string> = { republic: "Respublika", region: "Hududlar", district: "Tumanlar", school: "Maktablar" };

const PERIODS: { key: RangeKey; label: string }[] = [
  { key: "today", label: "Bugun" },
  { key: "7d", label: "7 kun" },
  { key: "30d", label: "30 kun" },
];

// Yangilanish: holat raqamlari — 30 soniyada (va jonli xabarda), grafiklar — 5 daqiqada
const LIVE_MS = 30_000;
const CHARTS_MS = 5 * 60_000;

/** Reyting darajalari (onlayn ulushi): rang hech qachon yolg'iz emas — foiz yozuvi yonida */
const RANK_LEVELS = [
  { min: 80, label: "80% va yuqori", color: "var(--status-good)" },
  { min: 65, label: "65–79%", color: "var(--status-warning)" },
  { min: 0, label: "65% dan past", color: "var(--status-critical)" },
];
const rankColor = (pct: number) => RANK_LEVELS.find((l) => pct >= l.min)!.color;

/** Qo'llab-quvvatlanmaydigan OT (Microsoft yordami tugagan, xavfsizlik yangilanishi kelmaydi) */
const UNSUPPORTED_OS = /^Windows (XP|Vista|7|8(\.1)?)$/;

/**
 * Umumiy panel: foydalanuvchi doirasidagi (respublika / viloyat / tuman / maktab) jonli holat va
 * tanlangan davr ko'rsatkichlari. Davr URL'da (?range=). Ma'lumoti yo'q blok "Ma'lumot hali mavjud emas" deydi.
 */
export function OverviewPage() {
  const user = useUser();
  const allowed = useCan();
  const navigate = useNavigate();
  const [range, setRange] = useRange("7d");
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));
  const today = isoDay(new Date());
  const yesterday = isoDay(addDays(new Date(), -1));

  // Qo'lda yangilash va davriy yangilash uchun hisoblagichlar
  const [liveNonce, setLiveNonce] = useState(0);
  const [chartNonce, setChartNonce] = useState(0);
  const bumpLive = useCallback(() => setLiveNonce((n) => n + 1), []);
  const bumpCharts = useCallback(() => setChartNonce((n) => n + 1), []);
  useRefresh(LIVE_MS, bumpLive);
  useRefresh(CHARTS_MS, bumpCharts);
  useReloadOnLive(bumpLive, 15_000);
  const refreshAll = () => {
    bumpLive();
    bumpCharts();
  };

  const node = useApi<NodeInfo>("/api/hierarchy/node");
  const summary = useApi<Summary>(`/api/stats/summary${qs({ from: range.from.toISOString(), to: range.to.toISOString(), _: liveNonce })}`);
  const overview = useApi<Overview>(`/api/stats/overview${qs({ _: liveNonce })}`);
  const [schoolFilter, setSchoolFilter] = useState<"all" | "problem" | "offline">("problem");
  const schools = useApi<SchoolStats>(`/api/stats/schools${qs({ filter: schoolFilter, limit: 10, _: liveNonce })}`);
  const canEvents = allowed("events.view");
  const events = useApi<{ items: EventItem[] }>(canEvents ? `/api/events${qs({ limit: 12, _: liveNonce })}` : null);
  const facets = useApi<{ facets: Facet[] }>(`/api/devices/facets${qs({ _: chartNonce })}`);

  const hourlyToday = useAnalytics({ metrics: ["active_devices"], dimensions: ["hour_of_day"], from: today, to: today }, {}, liveNonce);
  const hourlyYesterday = useAnalytics({ metrics: ["active_devices"], dimensions: ["hour_of_day"], from: yesterday, to: yesterday }, {}, chartNonce);
  const activeDays = useAnalytics({ metrics: ["active_devices"], dimensions: ["day"], from: yesterday, to: today }, {}, liveNonce);
  const apps = useAnalytics({ metrics: ["app_hours", "app_devices"], dimensions: ["app"], from, to, limit: 8 }, {}, chartNonce);
  const os = useAnalytics({ metrics: ["devices"], dimensions: ["os_name"] }, {}, chartNonce);
  const health = useAnalytics({ metrics: ["broken", "open_alerts", "agent_errors", "unclean_shutdowns", "disconnects"], from, to }, {}, liveNonce);
  const hwChanges = useAnalytics(
    { metrics: ["alerts", "alert_devices"], dimensions: ["alert_kind"], filters: { alert_category: ["hardware"] }, from, to },
    {},
    chartNonce,
  );
  const regions = useAnalytics(user.level === "republic" ? { metrics: ["online_pct", "devices", "online"], dimensions: ["region"] } : null, {}, liveNonce);

  const scopeName = node.data?.name ?? "…";
  usePageMeta({
    title: "Umumiy panel",
    crumbs: node.data ? [{ label: node.data.path.map((p) => p.name).join(" › ") }] : [],
  });

  const t = summary.data?.totals;
  const ov = overview.data;
  const hv = health.data?.rows[0]?.values ?? [];

  // Soatlik faollik: bugun (hozirgi soatgacha) va kecha
  const hours = Array.from({ length: 24 }, (_, h) => h);
  const nowHour = Number(new Date().toLocaleString("en-GB", { timeZone: "Asia/Tashkent", hour: "2-digit", hour12: false }));
  const byHour = (res: typeof hourlyToday.data) => new Map(res?.rows.map((r) => [Number(r.dims[0].key), r.values[0] ?? 0]));
  const tMap = byHour(hourlyToday.data);
  const yMap = byHour(hourlyYesterday.data);
  const peak = hours.filter((h) => h <= nowHour).reduce((best, h) => ((tMap.get(h) ?? 0) > (tMap.get(best) ?? 0) ? h : best), 0);
  const dayVal = (d: string) => activeDays.data?.rows.find((r) => r.dims[0].key === d)?.values[0] ?? 0;

  // Uskuna holati — Kompyuterlar sahifasi fasetlaridan (bitta so'rov)
  const facet = (id: string) => facets.data?.facets.find((f) => f.id === id);
  const sum = (id: string, pred: (key: string) => boolean) =>
    facet(id)
      ?.values.filter((v) => pred(v.key))
      .reduce((a, v) => a + v.count, 0) ?? 0;
  const hwTotal = sum("status", () => true);
  const lowRam = sum("ram_size", (k) => Number(k) > 0 && Number(k) <= 4);
  const outdatedCpu = sum("cpu_gen", isOutdatedGen);
  const hdd = sum("disk_type", (k) => k === "HDD");
  const noCamera = sum("camera", (k) => k === "no");
  const ramKnown = sum("ram_size", (k) => k !== "0");
  const ramKeys = (facet("ram_size")?.values ?? []).filter((v) => Number(v.key) > 0 && Number(v.key) <= 4).map((v) => v.key);
  const genKeys = (facet("cpu_gen")?.values ?? []).filter((v) => isOutdatedGen(v.key)).map((v) => v.key);

  const osRows = os.data?.rows ?? [];
  const unsupported = osRows.filter((r) => UNSUPPORTED_OS.test(r.dims[0].key)).reduce((a, r) => a + (r.values[0] ?? 0), 0);
  const win10 = osRows.find((r) => r.dims[0].key === "Windows 10")?.values[0] ?? 0;

  const exportSchools = () => {
    const items = schools.data?.items ?? [];
    downloadCsv(
      "maktablar-holati.csv",
      ["Maktab", "Tuman", "Hudud", "Kompyuterlar", "Onlayn", "Aloqa yo'q", "O'chiq", "Onlayn ulushi (%)", "Oxirgi signal"],
      items.map((s) => [
        s.name,
        s.district_name,
        s.region_name,
        s.total,
        s.online,
        s.no_connection,
        s.offline,
        Math.round((s.online / s.total) * 1000) / 10,
        fmtDateTime(s.last_seen_at),
      ]),
    );
  };

  return (
    <>
      {/* ---------------- 1. Sarlavha ---------------- */}
      <div className="page-head">
        <p>
          <b>{scopeName}</b> bo'yicha jonli holat{ov ? `: ${fmtTime(ov.generated_at)} holatiga` : ""}. Davr tanlovi faollik, dasturlar va ogohlantirishlarga
          ta'sir qiladi.
        </p>
        <div className="row row--wrap" style={{ gap: 8 }}>
          <Segmented value={range.key} options={PERIODS} onChange={setRange} label="Davr" />
          <button className="icon-btn" onClick={refreshAll} aria-label="Yangilash" title="Hozir yangilash">
            <Ic name="refresh" />
          </button>
        </div>
      </div>

      {/* ---------------- 2. Hero: hozir nechta kompyuter onlayn ---------------- */}
      <section className={summary.loading && !t ? "hero is-loading" : "hero"}>
        <div className="hero__main">
          <div className="hero__live">
            <span className="pulse" /> Hozir onlayn
          </div>
          <div className="hero__big">
            {t ? fmtNumber(t.online) : "—"}
            <small> / {t ? fmtNumber(t.total) : "—"}</small>
          </div>
          <div className="hero__sub">
            {t ? `${fmtPercent(t.percent.online)} kompyuter serverga ulangan` : (summary.error ?? "Yuklanmoqda…")}
            {ov && <span className="hero__hint"> · oxirgi {ov.alive_ttl_seconds} soniyada signal yuborganlar</span>}
          </div>
          {t && (
            <>
              <div className="hero__split" role="img" aria-label={`Onlayn ${t.online}, aloqa yo'q ${t.no_connection}, o'chiq ${t.offline}`}>
                {(["online", "no_connection", "offline"] as const).map((s) =>
                  t[s] > 0 ? (
                    <span
                      key={s}
                      style={{ flexGrow: t[s], background: s === "online" ? "#7cf29a" : s === "no_connection" ? "#ffc25c" : "rgba(255,255,255,.38)" }}
                    />
                  ) : null,
                )}
              </div>
              <div className="hero__legend">
                <span>
                  <i style={{ background: "#7cf29a" }} /> Onlayn {fmtNumber(t.online)}
                </span>
                <span>
                  <i style={{ background: "#ffc25c" }} /> Aloqa yo'q {fmtNumber(t.no_connection)}
                </span>
                <span>
                  <i style={{ background: "rgba(255,255,255,.38)" }} /> O'chiq {fmtNumber(t.offline)}
                </span>
              </div>
            </>
          )}
        </div>
        <div className="hero__minis">
          <div className="hero__mini">
            <span>
              <Ic name="school" size="xs" /> Maktablar qamrovi
            </span>
            <b>{ov ? `${fmtNumber(ov.coverage.schools_covered)} / ${fmtNumber(ov.coverage.schools)}` : "—"}</b>
            <small>
              {ov
                ? `${fmtNumber(ov.coverage.regions_covered)} hudud · ${fmtNumber(ov.coverage.districts_covered)} / ${fmtNumber(ov.coverage.districts)} tuman`
                : "agent o'rnatilgan maktablar"}
            </small>
          </div>
          <div className="hero__mini">
            <span>
              <Ic name="trend" size="xs" /> Bugun yoqilgan
            </span>
            <b>{activeDays.data ? fmtNumber(dayVal(today)) : "—"}</b>
            <small>{activeDays.data ? deltaText(dayVal(today), dayVal(yesterday)) : "kompyuter"}</small>
          </div>
          <div className="hero__mini">
            <span>
              <Ic name="clock" size="xs" /> O'rtacha ish vaqti
            </span>
            <b className="is-long">{t ? fmtDuration(t.avg_uptime_seconds_per_day) : "—"}</b>
            <small>kuniga, bitta kompyuter</small>
          </div>
        </div>
      </section>

      {/* ---------------- 3. KPI ---------------- */}
      <div className="kpis">
        <Kpi
          icon="monitor"
          label="Jami kompyuterlar"
          value={t ? fmtNumber(t.total) : "—"}
          note={t ? `${fmtNumber(t.broken)} tasi nosoz deb belgilangan` : undefined}
          loading={summary.loading && !t}
        />
        <Kpi
          icon="trend"
          tone="success"
          label="Davrda yoqilgan"
          value={t ? fmtPercent(t.percent.active) : "—"}
          note={t ? `${fmtNumber(t.inactive)} tasi umuman yoqilmagan` : undefined}
          loading={summary.loading && !t}
        />
        <Kpi
          icon="alert"
          tone="error"
          label="Hal qilinmagan ogohlantirish"
          value={hv[1] != null ? fmtNumber(hv[1]) : "—"}
          note={allowed("alerts.view") ? <Link to="/alerts">Ogohlantirishlarni ko'rish →</Link> : undefined}
          loading={health.loading && !health.data}
        />
        <Kpi
          icon="power"
          tone="warning"
          label="Kutilmagan o'chishlar"
          value={hv[3] != null ? fmtNumber(hv[3]) : "—"}
          note="tok o'chishi yoki qotib qolish"
          loading={health.loading && !health.data}
        />
      </div>

      {/* ---------------- 4. Faollik + tizim salomatligi ---------------- */}
      <div className="flex-wrap">
        <div className="grow-2">
          <Card
            title="Kun davomida faollik"
            subtitle="Har soatda yoqilgan kompyuterlar — bugun va kecha (punktir)"
            loading={hourlyToday.loading && !hourlyToday.data}
            error={hourlyToday.error}
            table={
              <table className="table table--dense">
                <thead>
                  <tr>
                    <th>Soat</th>
                    <th className="num">Bugun</th>
                    <th className="num">Kecha</th>
                  </tr>
                </thead>
                <tbody>
                  {hours.map((h) => (
                    <tr key={h}>
                      <td>{String(h).padStart(2, "0")}:00</td>
                      <td className="num">{h <= nowHour ? fmtNumber(tMap.get(h) ?? 0) : "—"}</td>
                      <td className="num">{fmtNumber(yMap.get(h) ?? 0)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            }
          >
            <LineChart
              x={hours.map((h) => ({
                key: String(h),
                label: `${String(h).padStart(2, "0")}`,
                title: `${String(h).padStart(2, "0")}:00 – ${String(h).padStart(2, "0")}:59`,
              }))}
              series={[
                { key: "today", label: "Bugun", color: SERIES[0], values: hours.map((h) => (h <= nowHour ? (tMap.get(h) ?? 0) : null)) },
                { key: "yesterday", label: "Kecha", color: "var(--series-other)", values: hours.map((h) => yMap.get(h) ?? 0), dashed: true },
              ]}
              format={(v) => `${fmtNumber(v)} ta`}
              yLabel="ta"
              area
            />
            <div className="tiles" style={{ marginTop: 12 }}>
              <Tile label="Shu soatda" value={fmtNumber(tMap.get(nowHour) ?? 0)} sub={`kecha shu payt: ${fmtNumber(yMap.get(nowHour) ?? 0)}`} />
              <Tile label="Bugungi cho'qqi" value={fmtNumber(tMap.get(peak) ?? 0)} sub={`${String(peak).padStart(2, "0")}:00 da`} />
              <Tile label="Kechagi cho'qqi" value={fmtNumber(Math.max(0, ...hours.map((h) => yMap.get(h) ?? 0)))} sub="kompyuter" />
            </div>
          </Card>
        </div>
        <div className="grow-1">
          <SystemHealth
            overview={ov}
            loading={overview.loading && !ov}
            error={overview.error}
            values={hv}
            canUpdate={allowed("updates.view") && user.level === "republic"}
          />
        </div>
      </div>

      {/* ---------------- 5. Hududlar ---------------- */}
      {user.level === "republic" && (
        <div className="flex-wrap">
          <div className="grow-2">
            <Card
              title="Hududlar xaritasi"
              subtitle="Onlayn kompyuterlar ulushi — hududni bosing"
              loading={regions.loading && !regions.data}
              error={regions.error}
            >
              <RegionMap
                data={(regions.data?.rows ?? []).map((r) => ({
                  code: r.dims[0].meta ?? "",
                  id: r.dims[0].key,
                  name: r.dims[0].label,
                  value: r.values[0],
                  extra: `${fmtNumber(r.values[2] ?? 0)} / ${fmtNumber(r.values[1] ?? 0)} ta onlayn`,
                }))}
                format={(v) => fmtPercent(v)}
                onSelect={(id) => navigate(`/explore${qs({ level: "region", id })}`)}
              />
            </Card>
          </div>
          <div className="grow-1">
            <ChildrenRanking
              summary={summary.data}
              loading={summary.loading && !summary.data}
              onOpen={(lvl, id) => navigate(`/explore${qs({ level: lvl, id })}`)}
            />
          </div>
        </div>
      )}

      {/* Viloyat / tuman foydalanuvchisi: xarita o'rniga bola tugunlar reytingi */}
      {user.level !== "republic" && summary.data?.child_level && (
        <ChildrenRanking
          summary={summary.data}
          loading={summary.loading && !summary.data}
          onOpen={(lvl, id) => navigate(`/explore${qs({ level: lvl, id })}`)}
        />
      )}

      <div className="grid-2">
        {/* ---------------- 6. Dasturlar ---------------- */}
        <Card
          title="Eng ko'p ishlatilgan dasturlar"
          subtitle="Faol oynada o'tkazilgan vaqt"
          loading={apps.loading && !apps.data}
          error={apps.error}
          empty={!apps.data?.rows.length}
          actions={
            <Link className="text-btn" to={`/analytics${qs({ preset: "top-apps" })}`}>
              Batafsil
            </Link>
          }
        >
          <BarList
            items={(apps.data?.rows ?? []).map((r) => {
              const vendor = appVendor(r.dims[0].label);
              return {
                key: r.dims[0].key,
                label: r.dims[0].label,
                icon: <AppVendorIcon name={r.dims[0].label} />,
                value: r.values[0] ?? 0,
                extra: `${vendor ? `${vendor.title} · ` : ""}${fmtNumber(r.values[1] ?? 0)} ta kompyuterda`,
              };
            })}
            format={(v) => fmtUnit(v, "hours")}
          />
        </Card>

        {/* ---------------- 7. Operatsion tizimlar ---------------- */}
        <Card title="Operatsion tizimlar" subtitle="Hozir ro'yxatdagi kompyuterlar" loading={os.loading && !os.data} error={os.error} empty={!osRows.length}>
          <Donut
            parts={osRows.slice(0, 7).map((r, i) => ({ key: r.dims[0].key, label: r.dims[0].label, value: r.values[0] ?? 0, color: SERIES[i] }))}
            format={fmtNumber}
            centerLabel="kompyuter"
          />
          {(unsupported > 0 || win10 > 0) && (
            <p className="note note--warning">
              <Ic name="alert" size="xs" />
              <span>
                {unsupported > 0 && (
                  <>
                    <b>{fmtNumber(unsupported)}</b> ta kompyuterda qo'llab-quvvatlanmaydigan OT (Windows 7 / 8) — xavfsizlik yangilanishi kelmaydi.{" "}
                  </>
                )}
                {win10 > 0 && (
                  <>
                    <b>{fmtNumber(win10)}</b> ta Windows 10 — Microsoft'ning asosiy yordami 2025-yil 14-oktabrda tugagan.
                  </>
                )}
              </span>
            </p>
          )}
        </Card>

        {/* ---------------- 8. Uskuna holati ---------------- */}
        <Card
          title="Qurilmalar holati"
          subtitle="Uskuna profili · bosing — shu kompyuterlar ro'yxati"
          loading={facets.loading && !facets.data}
          error={facets.error}
          empty={facets.data !== undefined && hwTotal === 0}
        >
          {ramKnown === 0 && facets.data ? (
            <p className="muted small">Ma'lumot hali mavjud emas — agentlar uskuna inventarini yubormagan.</p>
          ) : (
            <div className="tiles tiles--2">
              <HwTile label="RAM 4 GB va kam" value={lowRam} of={hwTotal} to={`/devices${qsList("ram_size", ramKeys)}`} />
              <HwTile
                label="Eskirgan protsessor"
                value={outdatedCpu}
                of={hwTotal}
                to={`/devices${qsList("cpu_gen", genKeys)}`}
                title="Windows 11 talabiga mos kelmaydi: Intel Core ≤7-avlod, AMD Ryzen 1000 va undan eski"
              />
              <HwTile label="HDD disk" value={hdd} of={hwTotal} to="/devices?disk_type=HDD" title="SSD'ga almashtirish kompyuterni sezilarli tezlashtiradi" />
              <HwTile label="Kamerasiz" value={noCamera} of={hwTotal} to="/devices?camera=no" title="Kamerani tekshirgan agentlar bo'yicha" />
            </div>
          )}
        </Card>

        {/* ---------------- 9. Uskuna o'zgarishlari ---------------- */}
        <Card
          title="Uskuna o'zgarishlari"
          subtitle="Tanlangan davrda: komponent olib qo'yildi, almashtirildi, qo'shildi"
          loading={hwChanges.loading && !hwChanges.data}
          error={hwChanges.error}
          empty={!hwChanges.data?.rows.length}
          actions={
            <Link className="text-btn" to="/alerts?category=hardware&status=all">
              Batafsil
            </Link>
          }
        >
          <BarList
            items={(hwChanges.data?.rows ?? []).map((r) => ({
              key: r.dims[0].key,
              label: ALERT_LABEL[r.dims[0].key] ?? r.dims[0].label,
              value: r.values[0] ?? 0,
              extra: `${fmtNumber(r.values[1] ?? 0)} ta kompyuterda`,
            }))}
            format={(v) => `${fmtNumber(v)} ta`}
          />
        </Card>
      </div>

      {/* ---------------- 10–11. Maktablar va jonli hodisalar ---------------- */}
      <div className="flex-wrap">
        <div className="grow-2">
          <Card
            title="E'tibor talab qiladigan maktablar"
            subtitle="Eng muammolisi birinchi: aloqasiz kompyuterlar ulushi, keyin onlayn ulushi"
            loading={schools.loading && !schools.data}
            error={schools.error}
            actions={
              <div className="row row--wrap" style={{ gap: 8 }}>
                <div className="chips" role="group" aria-label="Maktablar filtri">
                  {(
                    [
                      ["all", "Barchasi"],
                      ["problem", "Muammoli"],
                      ["offline", "Oflayn"],
                    ] as const
                  ).map(([k, label]) => (
                    <button
                      key={k}
                      className={schoolFilter === k ? "chip is-selected" : "chip"}
                      aria-pressed={schoolFilter === k}
                      onClick={() => setSchoolFilter(k)}
                    >
                      {label} {schools.data && <span className="muted">{fmtNumber(schools.data.counts[k])}</span>}
                    </button>
                  ))}
                </div>
                <button className="btn-ghost btn-sm" onClick={exportSchools} disabled={!schools.data?.items.length}>
                  <Ic name="download" size="xs" /> CSV
                </button>
              </div>
            }
          >
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Maktab</th>
                    <th className="num">Kompyuterlar</th>
                    <th>Onlayn</th>
                    <th className="num">Aloqa yo'q</th>
                    <th>Oxirgi signal</th>
                  </tr>
                </thead>
                <tbody>
                  {schools.data?.items.map((s) => {
                    const pct = (s.online / s.total) * 100;
                    return (
                      <tr key={s.id} className="is-clickable" onClick={() => navigate(`/devices${qs({ level: "school", id: s.id })}`)}>
                        <td>
                          <b>{s.name}</b>
                          <div className="sub">
                            {s.district_name}, {s.region_name}
                          </div>
                        </td>
                        <td className="num">{fmtNumber(s.total)}</td>
                        <td>
                          <div className="meter" title={`${fmtNumber(s.online)} / ${fmtNumber(s.total)} onlayn`}>
                            <span style={{ width: `${pct}%`, background: rankColor(pct) }} />
                          </div>
                          <div className="sub">{fmtPercent(Math.round(pct * 10) / 10)}</div>
                        </td>
                        <td className="num" style={s.no_connection ? { color: "var(--status-warning-ink, inherit)", fontWeight: 600 } : undefined}>
                          {fmtNumber(s.no_connection)}
                        </td>
                        <td className="muted">{fmtAgo(s.last_seen_at)}</td>
                      </tr>
                    );
                  })}
                  {schools.data?.items.length === 0 && (
                    <tr>
                      <td colSpan={5} className="muted empty">
                        {schoolFilter === "all" ? "Hali agent o'rnatilgan maktab yo'q" : "Bunday maktab yo'q — hammasi joyida"}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
        {canEvents && (
          <div className="grow-1">
            <Card
              title="Jonli hodisalar"
              subtitle="Holat o'zgarishlari, ogohlantirishlar va agent xatolari"
              loading={events.loading && !events.data}
              error={events.error}
              empty={events.data?.items.length === 0}
              actions={
                <Link className="text-btn" to="/logs">
                  Loglar
                </Link>
              }
            >
              <ul className="evfeed">
                {events.data?.items.map((e, i) => {
                  const d = describeEvent(e);
                  return (
                    <li key={`${e.time}-${e.device_id}-${i}`} className={`evfeed__item lvl-${e.level}`}>
                      <span className="evfeed__ic">
                        <Ic name={d.icon} size="xs" />
                      </span>
                      <span className="evfeed__body">
                        <b>{d.title}</b>
                        <small>
                          <Link to={`/devices/${e.device_id}`}>{e.hostname}</Link> · {e.school_name}
                          {d.detail && ` · ${d.detail}`}
                        </small>
                      </span>
                      <time className="evfeed__time" dateTime={e.time} title={fmtDateTime(e.time)}>
                        {fmtTime(e.time)}
                      </time>
                    </li>
                  );
                })}
              </ul>
            </Card>
          </div>
        )}
      </div>
    </>
  );
}

const qsList = (key: string, values: string[]) => (values.length ? "?" + values.map((v) => `${key}=${encodeURIComponent(v)}`).join("&") : "");

function deltaText(now: number, before: number): string {
  if (!before) return "kecha ma'lumot yo'q";
  const d = now - before;
  return `${d >= 0 ? "+" : "−"}${fmtNumber(Math.abs(d))} kechaga nisbatan (hozirgacha)`;
}

function Tile({ label, value, sub }: { label: string; value: string; sub: string }) {
  return (
    <div className="tile tile--flat">
      <span className="tile-label">{label}</span>
      <span className="tile-value">{value}</span>
      <span className="tile-note">{sub}</span>
    </div>
  );
}

function HwTile({ label, value, of, to, title }: { label: string; value: number; of: number; to: string; title?: string }) {
  return (
    <Link className={`tile tile--link ${value ? "tone-warning" : "tone-neutral"}`} to={to} title={title}>
      <span className="tile-label" style={{ color: "inherit" }}>
        {label}
      </span>
      <span className="tile-value">{fmtNumber(value)}</span>
      <span className="tile-note">{of ? fmtPercent(Math.round((value / of) * 1000) / 10) : "—"}</span>
    </Link>
  );
}

/** Tizim salomatligi: agentlarning eng yangi versiyadagi ulushi va xatolar. */
function SystemHealth({
  overview: ov,
  loading,
  error,
  values: hv,
  canUpdate,
}: {
  overview?: Overview;
  loading: boolean;
  error: string | null;
  values: (number | null)[];
  canUpdate: boolean;
}) {
  const a = ov?.agents;
  const pct = a && a.total && a.latest ? (a.on_latest / a.total) * 100 : null;
  return (
    <Card
      title="Tizim salomatligi"
      subtitle="Agent versiyalari va tanlangan davrdagi xatolar"
      loading={loading}
      error={error}
      actions={
        canUpdate ? (
          <Link className="text-btn" to="/updates">
            Yangilash rejasi
          </Link>
        ) : undefined
      }
    >
      {a && (
        <div className="health">
          <div className="health__ring">
            {pct === null ? (
              <p className="muted small">{a.latest ? "Kompyuter yo'q" : "Ma'lumot hali mavjud emas — reliz tarqatilmagan"}</p>
            ) : (
              <Donut
                parts={[
                  { key: "latest", label: `Eng yangi (${a.latest})`, value: a.on_latest, color: "var(--status-good)" },
                  { key: "old", label: "Eski versiya", value: a.total - a.on_latest, color: "var(--state-off)" },
                ]}
                format={fmtNumber}
                centerLabel={fmtPercent(Math.round(pct * 10) / 10)}
              />
            )}
          </div>
          <dl className="kv kv--compact">
            <dt>Agentlar</dt>
            <dd>{fmtNumber(a.total)}</dd>
            <dt>Eng yangi versiya</dt>
            <dd className="mono">{a.latest || "—"}</dd>
            <dt>Versiyalar soni</dt>
            <dd>{fmtNumber(a.versions.length)}</dd>
            <dt>Agent xatolari</dt>
            <dd>{hv[2] != null ? fmtNumber(hv[2]) : "—"}</dd>
            <dt>Aloqa uzilishlari</dt>
            <dd>{hv[4] != null ? fmtNumber(hv[4]) : "—"}</dd>
            <dt>Nosoz kompyuterlar</dt>
            <dd>{hv[0] != null ? fmtNumber(hv[0]) : "—"}</dd>
          </dl>
        </div>
      )}
    </Card>
  );
}

/** Bola tugunlar reytingi (onlayn ulushi bo'yicha), daraja ranglari bilan. */
function ChildrenRanking({ summary, loading, onOpen }: { summary?: Summary; loading: boolean; onOpen: (level: Level, id: number) => void }) {
  const lvl = summary?.child_level;
  const rows = [...(summary?.children ?? [])].filter((c) => c.total > 0).sort((a, b) => b.percent.online - a.percent.online || b.total - a.total);
  const empty = (summary?.children ?? []).length - rows.length;
  return (
    <Card
      title={lvl ? `${CHILD_TITLE[lvl]} reytingi` : "Reyting"}
      subtitle="Onlayn kompyuterlar ulushi · bosing — ichkariga"
      loading={loading}
      empty={rows.length === 0}
      actions={
        <Link className="text-btn" to="/explore">
          Barchasi
        </Link>
      }
    >
      <ul className="legend">
        {RANK_LEVELS.map((l) => (
          <li key={l.label}>
            <span className="legend-key" style={{ background: l.color }} /> {l.label}
          </li>
        ))}
      </ul>
      <ol className="rank">
        {rows.slice(0, 14).map((c, i) => (
          <li key={c.id}>
            <button
              className="rank__row"
              onClick={() => lvl && onOpen(lvl, c.id)}
              title={`${fmtNumber(c.online)} / ${fmtNumber(c.total)} onlayn · ${STATUS_META.no_connection.label}: ${fmtNumber(c.no_connection)}`}
            >
              <span className="rank__n">{i + 1}</span>
              <span className="rank__name">{c.name}</span>
              <span className="rank__bar">
                <span style={{ width: `${c.percent.online}%`, background: rankColor(c.percent.online) }} />
              </span>
              <b className="rank__v">{fmtPercent(c.percent.online)}</b>
            </button>
          </li>
        ))}
      </ol>
      {empty > 0 && <p className="muted small">{fmtNumber(empty)} tasida hali kompyuter yo'q</p>}
    </Card>
  );
}
