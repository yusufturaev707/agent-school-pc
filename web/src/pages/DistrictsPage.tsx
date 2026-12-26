import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import type { DistrictStat, Level, SchoolStats } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { SplitBar } from "../components/charts/SplitBar";
import { Ic } from "../components/Icon";
import type { MapFocus } from "../components/map/GeoMap";
import { usePageMeta } from "../components/PageMeta";
import { SortTh, useSort } from "../components/SortTh";
import { STATUS_META } from "../components/Status";
import { Segmented, Stat } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { downloadCsv } from "../lib/csv";
import { fmtNumber, fmtPercent, isoDay } from "../lib/format";
import { shareColor } from "../lib/schools";

// MapLibre faqat xarita kerak bo'lganda yuklanadi
const GeoMap = lazy(() => import("../components/map/GeoMap"));

/** Xarita rangi — hozirgi holat ko'rsatkichlari (katalogdagi ID'lar; davrga bog'liq emas) */
const METRICS = [
  { key: "online_pct", label: "Onlayn ulush", unit: "percent" },
  { key: "no_connection", label: "Aloqa yo'q", unit: "count" },
  { key: "offline", label: "O'chiq", unit: "count" },
  { key: "devices", label: "Kompyuterlar", unit: "count" },
] as const;
type MetricKey = (typeof METRICS)[number]["key"];

type Children = { level: Level | null; items: { id: number; name: string }[] };

const share = (d: { devices: number; online: number }) => (d.devices ? Math.round((d.online / d.devices) * 1000) / 10 : null);
const perSchool = (d: DistrictStat) => (d.schools_covered ? Math.round((d.devices / d.schools_covered) * 10) / 10 : null);
const splitParts = (d: { online: number; no_connection: number; offline: number }) =>
  (["online", "no_connection", "offline"] as const).map((k) => ({ key: k, label: STATUS_META[k].label, value: d[k], color: STATUS_META[k].color }));

/** Foydalanuvchi doirasi — xaritaning boshlang'ich fokusi */
function baseFocus(u: ReturnType<typeof useUser>): MapFocus {
  if (u.level === "region") return { level: "region", id: u.region_id };
  if (u.level === "district") return { level: "district", id: u.district_id };
  return { level: "republic" };
}

/**
 * Tumanlar: xaritada (tanlangan ko'rsatkich bo'yicha rang), yon kartada tanlangan tuman
 * tafsiloti va pastda reyting jadvali. Viloyat, tuman va ko'rsatkich URL'da saqlanadi.
 */
export function DistrictsPage() {
  const user = useUser();
  const [params, setParams] = useSearchParams();
  const region = params.get("region") ?? "";
  const selectedId = Number(params.get("district")) || null;
  const metricKey = (METRICS.some((m) => m.key === params.get("metric")) ? params.get("metric") : "online_pct") as MetricKey;
  const mode = params.get("mode") === "3d" ? "3d" : "2d";
  const set = (patch: Record<string, string | null>) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        for (const [k, v] of Object.entries(patch)) v ? n.set(k, v) : n.delete(k);
        return n;
      },
      { replace: true },
    );

  const children = useApi<Children>("/api/hierarchy/children");
  const regions = children.data?.level === "region" ? children.data.items : [];
  const regionName = regions.find((r) => String(r.id) === region)?.name;
  usePageMeta({ title: "Tumanlar", crumbs: [{ label: "Tuzilma" }, ...(regionName ? [{ label: regionName }] : [])] });

  const scope = region ? { level: "region", id: region } : {};
  const stats = useApi<{ items: DistrictStat[] }>(`/api/stats/districts${qs(scope)}`, { refreshMs: 60_000 });
  useReloadOnLive(stats.reload, 30_000);
  const items = useMemo(() => stats.data?.items ?? [], [stats.data]);
  const selected = items.find((d) => d.id === selectedId) ?? null;

  const [qInput, setQInput] = useState("");
  const q = qInput.trim().toLocaleLowerCase("uz");
  const shown = useMemo(() => (q ? items.filter((d) => d.name.toLocaleLowerCase("uz").includes(q)) : items), [items, q]);
  const { sorted, sort, toggle } = useSort(
    shown,
    {
      name: (d) => d.name,
      schools: (d) => d.schools,
      devices: (d) => d.devices,
      online: (d) => share(d),
      no_connection: (d) => d.no_connection,
      offline: (d) => d.offline,
      alerts: (d) => d.open_alerts,
      density: (d) => perSchool(d),
    },
    { key: "online", dir: 1 }, // eng past onlayn ulush — birinchi
  );

  const t = useMemo(() => {
    const sum = (k: keyof DistrictStat) => items.reduce((s, d) => s + (d[k] as number), 0);
    return {
      districts: items.length,
      withDevices: items.filter((d) => d.devices > 0).length,
      schools: sum("schools"),
      covered: sum("schools_covered"),
      devices: sum("devices"),
      online: sum("online"),
      no_connection: sum("no_connection"),
      offline: sum("offline"),
      alerts: sum("open_alerts"),
      alertDevices: sum("alert_devices"),
    };
  }, [items]);
  const pctOf = (n: number) => (t.devices ? fmtPercent(Math.round((n / t.devices) * 1000) / 10) : "—");

  const metric = METRICS.find((m) => m.key === metricKey)!;
  const today = isoDay(new Date());
  const focus: MapFocus = region ? { level: "region", id: region } : baseFocus(user);
  const pick = (id: number | null) => set({ district: id ? String(id) : null });

  return (
    <>
      <div className="page-head">
        <p>Tumanlar va shaharlar: xaritada rang — tanlangan ko'rsatkich. Tumanni xaritada yoki jadvalda bosing — tafsiloti o'ngda.</p>
        <nav className="pills" aria-label="Bog'liq bo'limlar">
          <Link className="pill" to={`/schools${qs({ region: region || undefined })}`}>
            Maktablar
          </Link>
          <Link className="pill" to={`/map${qs({ layers: "d" })}`}>
            To'liq xarita
          </Link>
        </nav>
      </div>

      <section className="stat-strip" aria-live="polite" aria-busy={stats.loading && !stats.data}>
        <Stat label="Tumanlar" value={stats.data ? fmtNumber(t.districts) : "—"} sub={`${fmtNumber(t.withDevices)} tasida kompyuter bor`} />
        <Stat label="Maktablar" value={stats.data ? fmtNumber(t.schools) : "—"} sub={`${fmtNumber(t.covered)} tasida agent`} />
        <Stat label="Kompyuterlar" value={stats.data ? fmtNumber(t.devices) : "—"} sub="ro'yxatdagi" />
        <Stat label="Onlayn" color={STATUS_META.online.color} value={stats.data ? fmtNumber(t.online) : "—"} sub={pctOf(t.online)} />
        <Stat label="Aloqa yo'q" color={STATUS_META.no_connection.color} value={stats.data ? fmtNumber(t.no_connection) : "—"} sub={pctOf(t.no_connection)} />
        <Stat label="O'chiq" color={STATUS_META.offline.color} value={stats.data ? fmtNumber(t.offline) : "—"} sub={pctOf(t.offline)} />
        <Stat
          label="Xavflar"
          color="var(--status-critical)"
          value={stats.data ? fmtNumber(t.alerts) : "—"}
          sub={`${fmtNumber(t.alertDevices)} ta kompyuterda`}
        />
      </section>

      <section className="card toolbar filterbar" aria-label="Filtrlar">
        {regions.length > 0 && (
          <label className="select-field">
            <span>Viloyat</span>
            <select value={region} onChange={(e) => set({ region: e.target.value, district: null })}>
              <option value="">Barcha viloyatlar</option>
              {regions.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </label>
        )}
        <Segmented
          value={metricKey}
          options={METRICS.map((m) => ({ key: m.key, label: m.label }))}
          onChange={(v) => set({ metric: v === "online_pct" ? null : v })}
          label="Xarita ko'rsatkichi"
        />
        <Segmented
          small
          value={mode}
          options={[
            { key: "2d", label: "2D" },
            { key: "3d", label: "3D" },
          ]}
          onChange={(v) => set({ mode: v === "3d" ? "3d" : null })}
          label="2D yoki 3D"
        />
      </section>

      <div className="layout-2">
        <div className="main-col">
          <Card
            title={regionName ? `${regionName} · tumanlar` : "Tumanlar xaritasi"}
            subtitle="Tumanni bosing — tafsiloti o'ngda. Kattalashtirish: Ctrl + g'ildirak"
          >
            <Suspense fallback={<div className="geomap geomap--embed geomap--loading">Xarita yuklanmoqda…</div>}>
              <GeoMap
                className="geomap--embed"
                embedded
                focus={focus}
                metric={{ id: metric.key, label: metric.label, unit: metric.unit }}
                from={today}
                to={today}
                mode={mode}
                layers={{ districts: true, schools: false, devices: false }}
                selected={selected ? { kind: "district", id: selected.id, name: selected.name, value: null } : null}
                onSelect={(s) => {
                  if (!s) pick(null);
                  else if (s.kind === "district") pick(s.id === selectedId ? null : s.id);
                  else if (s.kind === "region") set({ region: s.id, district: null });
                }}
              />
            </Suspense>
          </Card>
        </div>
        <aside className="side card detail" aria-live="polite" aria-label="Tanlangan tuman">
          {selected ? (
            <DistrictDetail d={selected} onClose={() => pick(null)} />
          ) : (
            <Lowest items={items} title={regionName ?? (user.level === "republic" ? "Respublika" : "")} onPick={pick} loading={stats.loading && !stats.data} />
          )}
        </aside>
      </div>

      <Card
        title={regionName ? `${regionName} tumanlari` : "Barcha tumanlar"}
        subtitle={`${fmtNumber(shown.length)} ta tuman · ${fmtNumber(shown.reduce((s, d) => s + d.schools, 0))} ta maktab · qatorni bosing — xaritada`}
        loading={stats.loading && !stats.data}
        error={stats.error}
        empty={shown.length === 0}
        actions={
          <>
            <label className="select-field select-field--inline">
              <span className="sr-only">Tuman qidirish</span>
              <input type="search" value={qInput} onChange={(e) => setQInput(e.target.value)} placeholder="Tuman nomi…" />
            </label>
            <button
              className="btn-ghost btn-sm"
              disabled={sorted.length === 0}
              onClick={() =>
                downloadCsv(
                  `tumanlar ${today}.csv`,
                  [
                    "ID",
                    "Tuman",
                    "Viloyat",
                    "Maktablar",
                    "Agentli maktablar",
                    "Kompyuterlar",
                    "Onlayn",
                    "Aloqa yo'q",
                    "O'chiq",
                    "Buzuq",
                    "Ochiq xavflar",
                    "Onlayn %",
                  ],
                  sorted.map((d) => [
                    d.id,
                    d.name,
                    d.region_name,
                    d.schools,
                    d.schools_covered,
                    d.devices,
                    d.online,
                    d.no_connection,
                    d.offline,
                    d.broken,
                    d.open_alerts,
                    share(d) ?? "",
                  ]),
                )
              }
            >
              <Ic name="download" size="xs" /> CSV
            </button>
          </>
        }
      >
        <div className="table-wrap tall">
          <table className="table table--dense">
            <thead>
              <tr>
                <SortTh k="name" sort={sort} onSort={toggle}>
                  Tuman
                </SortTh>
                <SortTh k="schools" sort={sort} onSort={toggle} numeric>
                  Maktablar
                </SortTh>
                <SortTh k="devices" sort={sort} onSort={toggle} numeric>
                  Kompyuterlar
                </SortTh>
                <SortTh k="online" sort={sort} onSort={toggle} numeric>
                  Onlayn
                </SortTh>
                <SortTh k="no_connection" sort={sort} onSort={toggle} numeric>
                  Aloqa yo'q
                </SortTh>
                <SortTh k="offline" sort={sort} onSort={toggle} numeric>
                  O'chiq
                </SortTh>
                <SortTh k="alerts" sort={sort} onSort={toggle} numeric>
                  Xavflar
                </SortTh>
                <SortTh k="density" sort={sort} onSort={toggle} numeric title="Agentli maktabga o'rtacha nechta kompyuter">
                  PC / maktab
                </SortTh>
                <th aria-label="Maktablari" />
              </tr>
            </thead>
            <tbody>
              {sorted.map((d) => {
                const p = share(d);
                const ppd = perSchool(d);
                return (
                  <tr
                    key={d.id}
                    className={d.id === selectedId ? "is-clickable is-selected" : "is-clickable"}
                    tabIndex={0}
                    onClick={() => {
                      pick(d.id);
                      window.scrollTo({ top: 0, behavior: "smooth" });
                    }}
                    onKeyDown={(k) => k.key === "Enter" && pick(d.id)}
                  >
                    <td>
                      <b>{d.name}</b>
                      <div className="sub">{d.region_name}</div>
                    </td>
                    <td className="num">
                      {fmtNumber(d.schools)}
                      {d.schools_covered < d.schools && <div className="sub">{fmtNumber(d.schools_covered)} tasida agent</div>}
                    </td>
                    <td className="num">{fmtNumber(d.devices)}</td>
                    <td className="num">
                      <div className="cell-split">
                        <b style={p !== null ? { color: shareColor(p) } : undefined}>{p !== null ? fmtPercent(p) : "—"}</b>
                        <SplitBar parts={splitParts(d)} />
                      </div>
                    </td>
                    <td className="num">{fmtNumber(d.no_connection)}</td>
                    <td className="num">{fmtNumber(d.offline)}</td>
                    <td className="num">{d.open_alerts ? <span className="chip chip--error">{fmtNumber(d.open_alerts)}</span> : "0"}</td>
                    <td className="num">{ppd !== null ? ppd.toLocaleString("uz-UZ") : "—"}</td>
                    <td className="num">
                      <Link
                        className="icon-btn"
                        to={`/schools${qs({ district: d.id })}`}
                        onClick={(e) => e.stopPropagation()}
                        aria-label={`${d.name} maktablari`}
                        title="Maktablari"
                      >
                        <Ic name="chevron" size="s" />
                      </Link>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  );
}

/** Hech narsa tanlanmagan: eng past onlayn ulushli tumanlar (kompyuteri borlari orasida) */
function Lowest({ items, title, onPick, loading }: { items: DistrictStat[]; title: string; onPick: (id: number) => void; loading: boolean }) {
  const list = items
    .filter((d) => d.devices > 0)
    .sort((a, b) => share(a)! - share(b)! || b.devices - a.devices)
    .slice(0, 6);
  return (
    <>
      {title && <div className="label">{title}</div>}
      <h3 className="detail__name">Tumanni tanlang</h3>
      {loading ? (
        <p className="muted">Yuklanmoqda…</p>
      ) : list.length === 0 ? (
        <p className="muted">Hali hech bir tumanda kompyuter ulanmagan.</p>
      ) : (
        <>
          <p className="muted small" style={{ margin: 0 }}>
            Eng past onlayn ulushli tumanlar:
          </p>
          <ul className="mini-bars">
            {list.map((d) => {
              const p = share(d)!;
              return (
                <li key={d.id}>
                  <button type="button" onClick={() => onPick(d.id)}>
                    <span className="mini-bars__name" title={d.name}>
                      {d.name}
                      <small>{d.region_name}</small>
                    </span>
                    <span className="meter">
                      <span style={{ width: `${p}%`, background: shareColor(p) }} />
                    </span>
                    <b className="num">{fmtPercent(p)}</b>
                  </button>
                </li>
              );
            })}
          </ul>
        </>
      )}
    </>
  );
}

/** Tanlangan tuman: holat, sonlar, e'tibor talab maktablar va o'tish tugmalari */
function DistrictDetail({ d, onClose }: { d: DistrictStat; onClose: () => void }) {
  const p = share(d);
  const worst = useApi<SchoolStats>(`/api/stats/schools${qs({ level: "district", id: d.id, limit: 5 })}`);
  // Boshqa tuman tanlanganda eski ro'yxat bir lahza ham ko'rinmasin
  const [shownFor, setShownFor] = useState(d.id);
  useEffect(() => {
    if (worst.data) setShownFor(d.id);
  }, [worst.data, d.id]);
  const schools = shownFor === d.id ? (worst.data?.items ?? []) : [];
  return (
    <>
      <div className="row row--between">
        <div className="label">{d.region_name}</div>
        <button className="icon-btn" onClick={onClose} aria-label="Tanlovni bekor qilish" title="Yopish">
          <Ic name="close" size="s" />
        </button>
      </div>
      <div>
        <h3 className="detail__name">{d.name}</h3>
        <div className="muted small">
          {fmtNumber(d.schools)} ta maktab{d.schools_covered < d.schools && ` (${fmtNumber(d.schools_covered)} tasida agent)`} · {fmtNumber(d.devices)} ta
          kompyuter
        </div>
      </div>
      <div>
        <div className="row row--between muted small">
          <span>Onlayn ulush</span>
          <b style={{ color: p !== null ? shareColor(p) : undefined, fontSize: "1.25rem" }}>{p !== null ? fmtPercent(p) : "—"}</b>
        </div>
        <div style={{ marginTop: 8 }}>
          <SplitBar parts={splitParts(d)} />
        </div>
      </div>
      <div className="tiles tiles--2">
        <div className="tile tile--flat">
          <span className="tile-label">Aloqa yo'q</span>
          <span className="tile-value">{fmtNumber(d.no_connection)}</span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">O'chiq</span>
          <span className="tile-value">{fmtNumber(d.offline)}</span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Xavflar</span>
          <span className="tile-value" style={d.open_alerts ? { color: "var(--error)" } : undefined}>
            {fmtNumber(d.open_alerts)}
          </span>
          {d.alert_devices > 0 && <span className="tile-note">{fmtNumber(d.alert_devices)} ta kompyuterda</span>}
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Buzuq</span>
          <span className="tile-value">{fmtNumber(d.broken)}</span>
        </div>
      </div>
      {schools.length > 0 && (
        <div>
          <div className="label" style={{ marginBottom: 4 }}>
            E'tibor talab maktablar
          </div>
          <ul className="toplist">
            {schools.map((s) => (
              <li key={s.id}>
                <Link to={`/schools${qs({ district: d.id, school: s.id })}`}>
                  <span className="toplist__name">{s.name}</span>
                  <span className="muted num small" style={{ whiteSpace: "nowrap" }}>
                    {fmtNumber(s.online)} / {fmtNumber(s.total)} onlayn
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
      <div className="stack" style={{ gap: 8, marginTop: "auto" }}>
        <Link to={`/schools${qs({ district: d.id })}`} className="btn detail__go">
          <Ic name="school" size="xs" /> Maktablarini ko'rish
        </Link>
        <Link to={`/devices${qs({ level: "district", id: d.id })}`} className="btn-ghost detail__go" style={{ marginTop: 0 }}>
          <Ic name="monitor" size="xs" /> Kompyuterlari
        </Link>
      </div>
    </>
  );
}
