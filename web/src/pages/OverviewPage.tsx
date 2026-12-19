import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { qs } from "../api/client";
import type { DeviceRow, Level, NodeInfo, Page, Summary } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { BarList } from "../components/charts/BarList";
import { Columns } from "../components/charts/Columns";
import { Donut } from "../components/charts/Donut";
import { LineChart } from "../components/charts/LineChart";
import { SERIES } from "../components/charts/palette";
import { RegionMap } from "../components/charts/RegionMap";
import { Ic } from "../components/Icon";
import { LiveFeed } from "../components/LiveFeed";
import { usePageMeta } from "../components/PageMeta";
import { STATUS_META, StatusBadge } from "../components/Status";
import { Kpi, Segmented } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { fmtAgo, fmtDayShort, fmtDuration, fmtNumber, fmtPercent, fmtUnit, isoDay } from "../lib/format";
import { OS_LABEL } from "../lib/labels";
import { addDays, resolveRange, type RangeKey } from "../lib/range";

// child_level bo'yicha: respublika ichida — viloyatlar (hududlar), viloyat ichida — tumanlar ...
const CHILD_TITLE: Record<Level, string> = { republic: "Respublika", region: "Hududlar", district: "Tumanlar", school: "Maktablar" };

type Period = "today" | "7d" | "30d";
const PERIODS: { key: Period; label: string }[] = [
  { key: "today", label: "Bugun" },
  { key: "7d", label: "7 kun" },
  { key: "30d", label: "30 kun" },
];

/**
 * Umumiy panel: foydalanuvchi doirasidagi (respublika / viloyat / tuman / maktab) hozirgi holat
 * va tanlangan davr bo'yicha asosiy ko'rsatkichlar. Raqamlar jonli yangilanadi.
 */
export function OverviewPage() {
  const user = useUser();
  const navigate = useNavigate();
  const [period, setPeriod] = useState<Period>("7d");
  const range = resolveRange(period as RangeKey);
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));
  const today = isoDay(new Date());
  const yesterday = isoDay(addDays(new Date(), -1));

  const node = useApi<NodeInfo>("/api/hierarchy/node");
  const summary = useApi<Summary>(`/api/stats/summary${qs({ from: range.from.toISOString(), to: range.to.toISOString() })}`);
  useReloadOnLive(summary.reload);
  const [liveNonce, setLiveNonce] = useState(0);
  useReloadOnLive(() => setLiveNonce((n) => n + 1), 30_000);

  const hourlyToday = useAnalytics({ metrics: ["active_devices"], dimensions: ["hour_of_day"], from: today, to: today }, {}, liveNonce);
  const hourlyYesterday = useAnalytics({ metrics: ["active_devices"], dimensions: ["hour_of_day"], from: yesterday, to: yesterday });
  const daily = useAnalytics({ metrics: ["active_devices"], dimensions: ["day"], from: isoDay(addDays(new Date(), -29)), to: today });
  const apps = useAnalytics({ metrics: ["app_hours", "app_devices"], dimensions: ["app"], from, to, limit: 8 });
  const os = useAnalytics({ metrics: ["devices"], dimensions: ["os"] });
  const versions = useAnalytics({ metrics: ["devices"], dimensions: ["agent_version"], limit: 6 });
  const health = useAnalytics({ metrics: ["broken", "open_alerts", "agent_errors", "unclean_shutdowns", "disconnects"], from, to }, {}, liveNonce);
  const regions = useAnalytics(user.role === "republic" ? { metrics: ["online_pct", "devices", "online"], dimensions: ["region"] } : null, {}, liveNonce);
  const attention = useApi<Page<DeviceRow>>(`/api/devices${qs({ status: "no_connection", page_size: 6 })}`);
  useReloadOnLive(attention.reload, 30_000);

  usePageMeta({
    title: "Umumiy panel",
    crumbs: node.data ? [{ label: node.data.path.map((p) => p.name).join(" › ") }] : [],
  });

  const t = summary.data?.totals;
  const hv = health.data?.rows[0]?.values ?? [];

  // Soatlik faollik: bugun (hozirgi soatgacha) va kecha
  const hours = Array.from({ length: 24 }, (_, h) => h);
  const nowHour = Number(new Date().toLocaleString("en-GB", { timeZone: "Asia/Tashkent", hour: "2-digit", hour12: false }));
  const byHour = (res: typeof hourlyToday.data) => {
    const m = new Map(res?.rows.map((r) => [Number(r.dims[0].key), r.values[0] ?? 0]));
    return m;
  };
  const tMap = byHour(hourlyToday.data);
  const yMap = byHour(hourlyYesterday.data);

  return (
    <>
      <div className="page-head">
        <p>
          {node.data?.name ?? "…"} bo'yicha kompyuterlar holati. Raqamlar jonli yangilanadi; davr tanlovi faollik va dasturlarga ta'sir qiladi.
        </p>
        <Segmented value={period} options={PERIODS} onChange={setPeriod} label="Davr" />
      </div>

      {/* ---------------- Hero: hozir nechta kompyuter onlayn ---------------- */}
      <section className={summary.loading && !t ? "hero is-loading" : "hero"}>
        <div className="hero__main">
          <div className="hero__live">
            <span className="pulse" /> Hozir onlayn
          </div>
          <div className="hero__big">
            {t ? fmtNumber(t.online) : "—"}
            <small> / {t ? fmtNumber(t.total) : "—"}</small>
          </div>
          <div className="hero__sub">{t ? `${fmtPercent(t.percent.online)} kompyuter serverga ulangan` : "Yuklanmoqda…"}</div>
          {t && (
            <>
              <div className="hero__split" role="img" aria-label={`Onlayn ${t.online}, aloqa yo'q ${t.no_connection}, o'chiq ${t.offline}`}>
                {(["online", "no_connection", "offline"] as const).map((s) =>
                  t[s] > 0 ? <span key={s} style={{ flexGrow: t[s], background: s === "online" ? "#7cf29a" : s === "no_connection" ? "#ffc25c" : "rgba(255,255,255,.38)" }} /> : null,
                )}
              </div>
              <div className="hero__legend">
                <span>
                  <i style={{ background: "#7cf29a" }} /> Onlayn
                </span>
                <span>
                  <i style={{ background: "#ffc25c" }} /> Yoniq, aloqa yo'q
                </span>
                <span>
                  <i style={{ background: "rgba(255,255,255,.38)" }} /> O'chiq
                </span>
              </div>
            </>
          )}
        </div>
        <div className="hero__minis">
          <div className="hero__mini">
            <span>
              <Ic name="wifiOff" size="xs" /> Aloqa yo'q
            </span>
            <b>{t ? fmtNumber(t.no_connection) : "—"}</b>
            <small>yoniq bo'lishi mumkin</small>
          </div>
          <div className="hero__mini">
            <span>
              <Ic name="power" size="xs" /> O'chiq
            </span>
            <b>{t ? fmtNumber(t.offline) : "—"}</b>
            <small>to'g'ri o'chirilgan</small>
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

      {/* ---------------- KPI ---------------- */}
      <div className="kpis">
        <Kpi icon="monitor" label="Jami kompyuterlar" value={t ? fmtNumber(t.total) : "—"} note={t ? `${fmtNumber(t.broken)} tasi nosoz deb belgilangan` : undefined} loading={summary.loading} />
        <Kpi
          icon="trend"
          tone="success"
          label="Davrda yoqilgan"
          value={t ? fmtPercent(t.percent.active) : "—"}
          note={t ? `${fmtNumber(t.inactive)} tasi umuman yoqilmagan` : undefined}
          loading={summary.loading}
        />
        <Kpi
          icon="alert"
          tone="error"
          label="Hal qilinmagan ogohlantirish"
          value={hv[1] !== undefined ? fmtNumber(hv[1] ?? 0) : "—"}
          note={<Link to="/alerts">Ogohlantirishlarni ko'rish →</Link>}
          loading={health.loading}
        />
        <Kpi
          icon="power"
          tone="warning"
          label="Kutilmagan o'chishlar"
          value={hv[3] !== undefined ? fmtNumber(hv[3] ?? 0) : "—"}
          note="tok o'chishi yoki qotib qolish"
          loading={health.loading}
        />
      </div>

      {/* ---------------- Faollik ---------------- */}
      <div className="flex-wrap">
        <div className="grow-2">
          <Card
            title="Bugungi faollik"
            subtitle="Har soatda yoqilgan kompyuterlar soni — bugun va kecha"
            loading={hourlyToday.loading}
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
              x={hours.map((h) => ({ key: String(h), label: `${String(h).padStart(2, "0")}`, title: `${String(h).padStart(2, "0")}:00 – ${String(h).padStart(2, "0")}:59` }))}
              series={[
                { key: "today", label: "Bugun", color: SERIES[0], values: hours.map((h) => (h <= nowHour ? (tMap.get(h) ?? 0) : null)) },
                { key: "yesterday", label: "Kecha", color: "var(--series-other)", values: hours.map((h) => yMap.get(h) ?? 0), dashed: true },
              ]}
              format={(v) => `${fmtNumber(v)} ta`}
              yLabel="ta"
              area
            />
          </Card>
        </div>
        <div className="grow-1">
          <Card title="Jonli lenta" subtitle="Kompyuterlar yoqilishi, o'chishi va ogohlantirishlar">
            <LiveFeed limit={10} />
          </Card>
        </div>
      </div>

      {/* ---------------- Hududlar ---------------- */}
      {user.role === "republic" && (
        <div className="flex-wrap">
          <div className="grow-2">
            <Card title="Hududlar xaritasi" subtitle="Onlayn kompyuterlar ulushi — hududni bosing" loading={regions.loading} error={regions.error}>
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
            <ChildrenRanking summary={summary.data} loading={summary.loading} onOpen={(lvl, id) => navigate(`/explore${qs({ level: lvl, id })}`)} />
          </div>
        </div>
      )}

      <div className="grid-3">
        {user.role !== "republic" && summary.data?.child_level && (
          <ChildrenRanking summary={summary.data} loading={summary.loading} onOpen={(lvl, id) => navigate(`/explore${qs({ level: lvl, id })}`)} />
        )}
        <Card
          title="Eng ko'p ishlatilgan dasturlar"
          subtitle="Faol oynada o'tkazilgan vaqt"
          loading={apps.loading}
          error={apps.error}
          empty={!apps.data?.rows.length}
          actions={
            <Link className="text-btn" to={`/analytics${qs({ preset: "top-apps" })}`}>
              Batafsil
            </Link>
          }
        >
          <BarList
            items={(apps.data?.rows ?? []).map((r) => ({
              key: r.dims[0].key,
              label: r.dims[0].label,
              value: r.values[0] ?? 0,
              extra: `${fmtNumber(r.values[1] ?? 0)} ta kompyuterda`,
            }))}
            format={(v) => fmtUnit(v, "hours")}
          />
        </Card>
        <Card title="Operatsion tizimlar" subtitle="Hozir ro'yxatdagi kompyuterlar" loading={os.loading} error={os.error} empty={!os.data?.rows.length}>
          <Donut
            parts={(os.data?.rows ?? []).map((r, i) => ({ key: r.dims[0].key, label: OS_LABEL[r.dims[0].key] ?? r.dims[0].label, value: r.values[0] ?? 0, color: SERIES[i] }))}
            format={fmtNumber}
            centerLabel="kompyuter"
          />
        </Card>
        <Card title="Tizim salomatligi" subtitle="Tanlangan davr bo'yicha" loading={health.loading} error={health.error}>
          <div className="tiles">
            <HealthTile label="Nosoz" value={hv[0]} tone="error" />
            <HealthTile label="Ochiq ogohlantirish" value={hv[1]} tone="error" />
            <HealthTile label="Agent xatolari" value={hv[2]} tone="warning" />
            <HealthTile label="Aloqa uzilishlari" value={hv[4]} tone="neutral" />
          </div>
        </Card>
        <Card title="Agent versiyalari" subtitle="Qaysi versiya nechta kompyuterda" loading={versions.loading} error={versions.error} empty={!versions.data?.rows.length}>
          <BarList items={(versions.data?.rows ?? []).map((r) => ({ key: r.dims[0].key, label: r.dims[0].label, value: r.values[0] ?? 0 }))} format={fmtNumber} />
        </Card>
        <Card title="Oxirgi 30 kun" subtitle="Har kuni yoqilgan kompyuterlar soni" loading={daily.loading} error={daily.error} empty={!daily.data?.rows.length}>
          <Columns
            x={(daily.data?.rows ?? []).map((r) => ({ key: r.dims[0].key, label: fmtDayShort(r.dims[0].key), title: r.dims[0].key.split("-").reverse().join(".") }))}
            series={[{ key: "a", label: "Faol kompyuterlar", color: SERIES[0], values: (daily.data?.rows ?? []).map((r) => r.values[0]) }]}
            format={(v) => `${fmtNumber(v)} ta`}
            height={200}
          />
        </Card>
        <Card
          title="E'tibor talab qiladi"
          subtitle="Yoniq bo'lishi mumkin, lekin aloqa yo'q"
          loading={attention.loading}
          error={attention.error}
          empty={!attention.data?.items.length}
          actions={
            <Link className="text-btn" to="/devices?status=no_connection">
              Hammasi
            </Link>
          }
        >
          <div className="stack" style={{ gap: 4 }}>
            {attention.data?.items.map((d) => (
              <Link key={d.id} to={`/devices/${d.id}`} className="gsearch__item" style={{ padding: "8px 6px" }}>
                <Ic name="monitor" size="s" />
                <span>
                  {d.hostname}
                  <small>
                    {d.school_name} · {fmtAgo(d.last_seen_at)}
                  </small>
                </span>
                <StatusBadge status={d.status} />
              </Link>
            ))}
          </div>
        </Card>
      </div>
    </>
  );
}

function HealthTile({ label, value, tone }: { label: string; value: number | null | undefined; tone: "error" | "warning" | "neutral" }) {
  return (
    <div className={`tile tone-${value ? tone : "neutral"}`}>
      <span className="tile-label" style={{ color: "inherit" }}>
        {label}
      </span>
      <span className="tile-value">{value === undefined ? "—" : fmtNumber(value ?? 0)}</span>
    </div>
  );
}

/** Bola tugunlar reytingi (onlayn ulushi bo'yicha). */
function ChildrenRanking({ summary, loading, onOpen }: { summary?: Summary; loading: boolean; onOpen: (level: Level, id: number) => void }) {
  const lvl = summary?.child_level;
  const rows = [...(summary?.children ?? [])].sort((a, b) => b.percent.online - a.percent.online || b.total - a.total);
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
      <BarList
        items={rows.slice(0, 14).map((c) => ({
          key: String(c.id),
          label: c.name,
          value: c.percent.online,
          extra: `${fmtNumber(c.online)} / ${fmtNumber(c.total)} ta onlayn · ${STATUS_META.no_connection.label}: ${fmtNumber(c.no_connection)}`,
        }))}
        format={fmtPercent}
        onSelect={lvl ? (id) => onOpen(lvl, Number(id)) : undefined}
      />
    </Card>
  );
}
