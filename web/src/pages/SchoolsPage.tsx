import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import type { GeoSchool } from "../api/geo";
import type { DistrictStat, Level } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { SplitBar } from "../components/charts/SplitBar";
import { Ic } from "../components/Icon";
import type { MapFocus, MapSelection } from "../components/map/GeoMap";
import { usePageMeta } from "../components/PageMeta";
import { SortTh, useSort } from "../components/SortTh";
import { STATUS_META } from "../components/Status";
import { Segmented, Stat } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { downloadCsv } from "../lib/csv";
import { fmtNumber, fmtPercent, isoDay } from "../lib/format";
import { SCHOOL_STATE, SCHOOL_STATE_ORDER, type SchoolState, schoolState, shareColor } from "../lib/schools";

// MapLibre faqat xarita kerak bo'lganda yuklanadi
const GeoMap = lazy(() => import("../components/map/GeoMap"));

type Children = { level: Level | null; items: { id: number; name: string }[] };
type SchoolsResp = { items: GeoSchool[]; truncated: boolean };

const PAGE = 50;
const LOCATIONS = [
  { key: "", label: "Barchasi" },
  { key: "yes", label: "Belgilangan" },
  { key: "no", label: "Belgilanmagan" },
] as const;

const share = (s: GeoSchool) => (s.devices ? Math.round((s.online / s.devices) * 1000) / 10 : null);
const splitParts = (s: GeoSchool) =>
  (["online", "no_connection", "offline"] as const).map((k) => ({ key: k, label: STATUS_META[k].label, value: s[k], color: STATUS_META[k].color }));
/** Koordinata matni: kartada 5 xona (~1 m), jadvalda 4 xona (~10 m) — joy tejash uchun */
const coord = (s: GeoSchool, digits = 5) =>
  s.latitude !== null && s.longitude !== null ? `${s.latitude.toFixed(digits)}, ${s.longitude.toFixed(digits)}` : null;

function baseFocus(u: ReturnType<typeof useUser>): MapFocus {
  if (u.level === "region") return { level: "region", id: u.region_id };
  if (u.level === "district") return { level: "district", id: u.district_id };
  if (u.level === "school") return { level: "school", id: u.school_id };
  return { level: "republic" };
}

/**
 * Maktablar: xaritada nuqta (rang — kompyuterlarining hozirgi holati), yon kartada tanlangan
 * maktab va pastda ro'yxat. Filtrlar xaritaga ham, jadvalga ham bir xil qo'llanadi; hammasi URL'da.
 * Koordinatasi kiritilmagan maktab tuman markazi atrofida "taxminiy" ko'rsatiladi.
 */
export function SchoolsPage() {
  const user = useUser();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const region = params.get("region") ?? "";
  const district = params.get("district") ?? "";
  const state = (SCHOOL_STATE_ORDER.includes(params.get("state") as SchoolState) ? params.get("state") : "") as SchoolState | "";
  const loc = (LOCATIONS.some((l) => l.key === params.get("loc")) ? params.get("loc") : "") as (typeof LOCATIONS)[number]["key"];
  const onlyAlerts = params.get("alerts") === "1";
  const schoolId = Number(params.get("school")) || null;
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

  const [qInput, setQInput] = useState(params.get("q") ?? "");
  useEffect(() => {
    const t = window.setTimeout(() => set({ q: qInput.trim() || null }), 300);
    return () => window.clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [qInput]);
  const q = (params.get("q") ?? "").toLocaleLowerCase("uz");

  const children = useApi<Children>("/api/hierarchy/children");
  const regions = children.data?.level === "region" ? children.data.items : [];
  // Tumanlar ro'yxati (tanlov va jadvaldagi nomlar uchun) — viloyat doirasida
  const dstats = useApi<{ items: DistrictStat[] }>(`/api/stats/districts${qs(region ? { level: "region", id: region } : {})}`);
  const districts = useMemo(() => dstats.data?.items ?? [], [dstats.data]);
  const districtById = useMemo(() => new Map(districts.map((d) => [d.id, d])), [districts]);
  // Tuman tanlangan bo'lsa (havola orqali kelganda ham) — viloyati ham ma'lum bo'ladi
  const districtInfo = district ? districtById.get(Number(district)) : undefined;
  const regionName = regions.find((r) => String(r.id) === region)?.name ?? districtInfo?.region_name;
  usePageMeta({
    title: "Maktablar",
    crumbs: [
      { label: "Tuzilma" },
      ...(regionName ? [{ label: regionName }] : []),
      ...(districtInfo ? [{ label: districtInfo.name, to: `/districts${qs({ district: districtInfo.id })}` }] : []),
    ],
  });

  const scope = district ? { level: "district", id: district } : region ? { level: "region", id: region } : {};
  const schools = useApi<SchoolsResp>(`/api/geo/schools${qs(scope)}`, { refreshMs: 60_000 });
  useReloadOnLive(schools.reload, 30_000);
  const all = useMemo(() => schools.data?.items ?? [], [schools.data]);

  const filtered = useMemo(
    () =>
      all.filter((s) => {
        if (state && schoolState(s) !== state) return false;
        if (loc === "yes" && s.latitude === null) return false;
        if (loc === "no" && s.latitude !== null) return false;
        if (onlyAlerts && s.open_alerts === 0) return false;
        if (q && !s.name.toLocaleLowerCase("uz").includes(q) && !s.code.toLocaleLowerCase("uz").includes(q)) return false;
        return true;
      }),
    [all, state, loc, onlyAlerts, q],
  );
  const { sorted, sort, toggle } = useSort(
    filtered,
    {
      name: (s) => s.name,
      district: (s) => districtById.get(s.district_id)?.name ?? "",
      devices: (s) => s.devices,
      online: (s) => s.online,
      no_connection: (s) => s.no_connection,
      offline: (s) => s.offline,
      // holat, uning ichida — onlayn ulushi pastroq birinchi
      state: (s) => SCHOOL_STATE_ORDER.indexOf(schoolState(s)) * 1000 + (share(s) ?? 0),
      alerts: (s) => s.open_alerts,
    },
    { key: "state", dir: 1 }, // eng muammolisi birinchi
  );
  const [limit, setLimit] = useState(PAGE);
  // Filtr o'zgarsa — yana birinchi sahifa (jonli yangilanish esa ko'rsatilgan sonni saqlaydi)
  const filterKey = JSON.stringify([scope, state, loc, onlyAlerts, q]);
  useEffect(() => setLimit(PAGE), [filterKey]);

  const counts = useMemo(() => {
    const byState: Record<SchoolState, number> = { good: 0, warning: 0, critical: 0, none: 0 };
    let devices = 0;
    let alerts = 0;
    let unlocated = 0;
    for (const s of filtered) {
      byState[schoolState(s)]++;
      devices += s.devices;
      if (s.open_alerts) alerts++;
      if (s.latitude === null) unlocated++;
    }
    return { byState, devices, alerts, unlocated };
  }, [filtered]);
  const pctOf = (n: number) => (filtered.length ? fmtPercent(Math.round((n / filtered.length) * 1000) / 10) : "—");

  const chosen = schoolId !== null ? (all.find((s) => s.id === schoolId) ?? null) : null;
  const selection: MapSelection | null = chosen ? { kind: "school", school: chosen, approx: chosen.latitude === null } : null;
  const mapRef = useRef<HTMLDivElement>(null);
  const today = isoDay(new Date());
  const focus: MapFocus = district ? { level: "district", id: district } : region ? { level: "region", id: region } : baseFocus(user);

  // Tumanlar tanlovi: viloyat tanlanmagan bo'lsa — viloyatlar bo'yicha guruhlab
  const districtGroups = useMemo(() => {
    const m = new Map<string, DistrictStat[]>();
    districts.forEach((d) => m.set(d.region_name, [...(m.get(d.region_name) ?? []), d]));
    return [...m.entries()];
  }, [districts]);

  return (
    <>
      <div className="page-head">
        <p>Maktablar xaritada: nuqta rangi — maktab kompyuterlarining hozirgi holati. Filtrlar xaritaga ham, ro'yxatga ham qo'llanadi.</p>
        <nav className="pills" aria-label="Bog'liq bo'limlar">
          <Link className="pill" to={`/districts${qs({ region: region || undefined })}`}>
            Tumanlar
          </Link>
          <Link
            className="pill"
            to={`/map${qs({ ...(district ? { level: "district", id: district } : region ? { level: "region", id: region } : {}), layers: "s" })}`}
          >
            To'liq xarita
          </Link>
        </nav>
      </div>

      <section className="card toolbar filterbar" aria-label="Filtrlar">
        {regions.length > 0 && (
          <label className="select-field">
            <span>Viloyat</span>
            <select
              value={region || (districtInfo ? String(districtInfo.region_id) : "")}
              onChange={(e) => set({ region: e.target.value, district: null, school: null })}
            >
              <option value="">Barcha viloyatlar</option>
              {regions.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </label>
        )}
        {user.level !== "district" && user.level !== "school" && (
          <label className="select-field">
            <span>Tuman</span>
            <select value={district} onChange={(e) => set({ district: e.target.value, school: null })}>
              <option value="">Barcha tumanlar</option>
              {region || districtGroups.length < 2
                ? districts.map((d) => (
                    <option key={d.id} value={d.id}>
                      {d.name}
                    </option>
                  ))
                : districtGroups.map(([name, list]) => (
                    <optgroup key={name} label={name}>
                      {list.map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name}
                        </option>
                      ))}
                    </optgroup>
                  ))}
            </select>
          </label>
        )}
        <label className="select-field">
          <span>Holat</span>
          <select value={state} onChange={(e) => set({ state: e.target.value })}>
            <option value="">Barcha holatlar</option>
            {SCHOOL_STATE_ORDER.map((k) => (
              <option key={k} value={k}>
                {SCHOOL_STATE[k].label}
              </option>
            ))}
          </select>
        </label>
        <label className="select-field">
          <span>Joylashuv</span>
          <select value={loc} onChange={(e) => set({ loc: e.target.value })}>
            {LOCATIONS.map((l) => (
              <option key={l.key} value={l.key}>
                {l.label}
              </option>
            ))}
          </select>
        </label>
        <label className="select-field grow">
          <span>Qidiruv</span>
          <input type="search" value={qInput} onChange={(e) => setQInput(e.target.value)} placeholder="Maktab nomi yoki kodi" />
        </label>
        <button
          type="button"
          className={onlyAlerts ? "chip active" : "chip"}
          aria-pressed={onlyAlerts}
          onClick={() => set({ alerts: onlyAlerts ? null : "1" })}
        >
          {onlyAlerts ? <Ic name="check" size="xs" /> : <i className="sw sw--round" style={{ background: "var(--status-critical)" }} />}
          Faqat xavfi borlar
        </button>
      </section>

      <section className="stat-strip" aria-live="polite" aria-busy={schools.loading && !schools.data}>
        <Stat label="Maktablar" value={schools.data ? fmtNumber(filtered.length) : "—"} sub={`${fmtNumber(counts.devices)} ta kompyuter`} />
        {SCHOOL_STATE_ORDER.map((k) => (
          <Stat
            key={k}
            label={SCHOOL_STATE[k].short}
            color={SCHOOL_STATE[k].color}
            value={schools.data ? fmtNumber(counts.byState[k]) : "—"}
            sub={pctOf(counts.byState[k])}
          />
        ))}
        <Stat label="Xavfi bor" color="var(--status-critical)" value={schools.data ? fmtNumber(counts.alerts) : "—"} sub="hal qilinmagan" />
        <Stat label="Joylashuvsiz" value={schools.data ? fmtNumber(counts.unlocated) : "—"} sub="koordinata kiritilmagan" />
      </section>

      <div className="layout-2">
        <div className="main-col" ref={mapRef}>
          <Card
            title={`${districtInfo?.name ?? regionName ?? "O'zbekiston"} · ${fmtNumber(filtered.length)} ta maktab`}
            subtitle="Nuqtani bosing — tafsiloti o'ngda. Bo'sh doira — joylashuvi taxminiy. Kattalashtirish: Ctrl + g'ildirak"
            actions={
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
            }
          >
            <Suspense fallback={<div className="geomap geomap--embed geomap--loading">Xarita yuklanmoqda…</div>}>
              <GeoMap
                className="geomap--embed"
                embedded
                focus={focus}
                metric={{ id: "online_pct", label: "Onlayn ulush", unit: "percent" }}
                from={today}
                to={today}
                mode={mode}
                layers={{ districts: !!(region || district) || user.level !== "republic", schools: true, devices: false }}
                schools={schools.data ? filtered : null}
                selected={selection}
                onSelect={(s) => {
                  if (!s) set({ school: null });
                  else if (s.kind === "school") set({ school: String(s.school.id) });
                  else if (s.kind === "district") set({ district: String(s.id), school: null });
                  else if (s.kind === "region") set({ region: s.id, district: null, school: null });
                  else navigate(`/devices/${s.device.id}`);
                }}
              />
            </Suspense>
          </Card>
        </div>
        <aside className="side card detail" aria-live="polite" aria-label="Tanlangan maktab">
          {chosen ? (
            <SchoolDetail s={chosen} district={districtById.get(chosen.district_id)} onClose={() => set({ school: null })} />
          ) : (
            <Worst items={filtered} districtById={districtById} loading={schools.loading && !schools.data} onPick={(id) => set({ school: String(id) })} />
          )}
        </aside>
      </div>

      <Card
        title="Maktablar ro'yxati"
        subtitle={`${fmtNumber(filtered.length)} ta maktab · ${fmtNumber(Math.min(limit, sorted.length))} tasi ko'rsatilgan · qatorni bosing — xaritada`}
        loading={schools.loading && !schools.data}
        error={schools.error}
        empty={sorted.length === 0}
        actions={
          <button
            className="btn-ghost btn-sm"
            disabled={sorted.length === 0}
            onClick={() =>
              downloadCsv(
                `maktablar ${today}.csv`,
                [
                  "ID",
                  "Kod",
                  "Maktab",
                  "Tuman",
                  "Viloyat",
                  "Kompyuterlar",
                  "Onlayn",
                  "Aloqa yo'q",
                  "O'chiq",
                  "Buzuq",
                  "Ochiq xavflar",
                  "Holat",
                  "Kenglik",
                  "Uzunlik",
                ],
                sorted.map((s) => {
                  const d = districtById.get(s.district_id);
                  return [
                    s.id,
                    s.code,
                    s.name,
                    d?.name,
                    d?.region_name,
                    s.devices,
                    s.online,
                    s.no_connection,
                    s.offline,
                    s.broken,
                    s.open_alerts,
                    SCHOOL_STATE[schoolState(s)].short,
                    s.latitude,
                    s.longitude,
                  ];
                }),
              )
            }
          >
            <Ic name="download" size="xs" /> CSV
          </button>
        }
      >
        {schools.data?.truncated && <p className="muted small">Maktablar juda ko'p — birinchi qismi ko'rsatilgan. Viloyat yoki tumanni tanlang.</p>}
        <div className="table-wrap tall">
          <table className="table table--dense table--compact">
            <thead>
              <tr>
                <SortTh k="name" sort={sort} onSort={toggle}>
                  Maktab
                </SortTh>
                <SortTh k="district" sort={sort} onSort={toggle}>
                  Tuman · viloyat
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
                <SortTh k="state" sort={sort} onSort={toggle}>
                  Holat
                </SortTh>
                <SortTh k="alerts" sort={sort} onSort={toggle} numeric>
                  Xavflar
                </SortTh>
                <th>Joylashuv</th>
                <th aria-label="Kompyuterlari" />
              </tr>
            </thead>
            <tbody>
              {sorted.slice(0, limit).map((s) => {
                const d = districtById.get(s.district_id);
                const st = SCHOOL_STATE[schoolState(s)];
                const c = coord(s, 4);
                return (
                  <tr
                    key={s.id}
                    className={s.id === schoolId ? "is-clickable is-selected" : "is-clickable"}
                    tabIndex={0}
                    onClick={() => {
                      set({ school: String(s.id) });
                      mapRef.current?.scrollIntoView({ behavior: "smooth", block: "center" });
                    }}
                    onKeyDown={(k) => k.key === "Enter" && set({ school: String(s.id) })}
                  >
                    <td className="ellipsis-cell">
                      <b>{s.name}</b>
                      <div className="sub mono">{s.code}</div>
                    </td>
                    <td>
                      {d?.name ?? "—"}
                      <div className="sub">{d?.region_name}</div>
                    </td>
                    <td className="num">
                      <div className="cell-split">
                        <b>{fmtNumber(s.devices)}</b>
                        <SplitBar parts={splitParts(s)} />
                      </div>
                    </td>
                    <td className="num">
                      {fmtNumber(s.online)}
                      {s.devices > 0 && <div className="sub">{fmtPercent(share(s)!)}</div>}
                    </td>
                    <td className="num">{fmtNumber(s.no_connection)}</td>
                    <td className="num">{fmtNumber(s.offline)}</td>
                    <td>
                      <span className={`chip ${st.chip}`}>
                        <i className="sw sw--round" style={{ background: st.color }} />
                        {st.short}
                      </span>
                    </td>
                    <td className="num">{s.open_alerts ? <span className="chip chip--error">{fmtNumber(s.open_alerts)}</span> : "0"}</td>
                    <td>{c ? <span className="mono">{c}</span> : <span className="muted small">Belgilanmagan</span>}</td>
                    <td className="num">
                      <Link
                        className="icon-btn"
                        to={`/devices${qs({ level: "school", id: s.id })}`}
                        onClick={(e) => e.stopPropagation()}
                        aria-label={`${s.name} kompyuterlari`}
                        title="Kompyuterlari"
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
        {sorted.length > limit && (
          <div className="load-more">
            <button className="btn-ghost" onClick={() => setLimit((l) => l + PAGE)}>
              Yana {Math.min(PAGE, sorted.length - limit)} ta ko'rsatish
            </button>
          </div>
        )}
      </Card>
    </>
  );
}

/** Hech narsa tanlanmagan: onlayn ulushi eng past maktablar (filtrlanganlar orasida) */
function Worst({
  items,
  districtById,
  loading,
  onPick,
}: {
  items: GeoSchool[];
  districtById: Map<number, DistrictStat>;
  loading: boolean;
  onPick: (id: number) => void;
}) {
  const list = items
    .filter((s) => s.devices > 0)
    .sort((a, b) => share(a)! - share(b)! || b.devices - a.devices)
    .slice(0, 6);
  return (
    <>
      <h3 className="detail__name">Maktabni tanlang</h3>
      {loading ? (
        <p className="muted">Yuklanmoqda…</p>
      ) : list.length === 0 ? (
        <p className="muted">Tanlangan filtrlar bo'yicha kompyuterli maktab yo'q.</p>
      ) : (
        <>
          <p className="muted small" style={{ margin: 0 }}>
            Onlayn ulushi eng past maktablar:
          </p>
          <ul className="mini-bars">
            {list.map((s) => {
              const p = share(s)!;
              return (
                <li key={s.id}>
                  <button type="button" onClick={() => onPick(s.id)}>
                    <span className="mini-bars__name" title={s.name}>
                      {s.name}
                      <small>{districtById.get(s.district_id)?.name}</small>
                    </span>
                    <span className="meter">
                      <span style={{ width: `${p}%`, background: shareColor(p) }} />
                    </span>
                    <b className="num">
                      {fmtNumber(s.online)}/{fmtNumber(s.devices)}
                    </b>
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

/** Tanlangan maktab: holat, sonlar, joylashuv va o'tish tugmalari */
function SchoolDetail({ s, district, onClose }: { s: GeoSchool; district?: DistrictStat; onClose: () => void }) {
  const p = share(s);
  const st = SCHOOL_STATE[schoolState(s)];
  const c = coord(s);
  return (
    <>
      <div className="row row--between">
        <div className="label">{district ? `${district.name}, ${district.region_name}` : "Maktab"}</div>
        <button className="icon-btn" onClick={onClose} aria-label="Tanlovni bekor qilish" title="Yopish">
          <Ic name="close" size="s" />
        </button>
      </div>
      <div>
        <h3 className="detail__name">{s.name}</h3>
        <div className="row row--wrap" style={{ gap: 8, marginTop: 6 }}>
          <span className={`chip ${st.chip}`}>
            <i className="sw sw--round" style={{ background: st.color }} />
            {st.short}
          </span>
          <span className="muted small mono">{s.code}</span>
        </div>
      </div>
      <div>
        <div className="row row--between muted small">
          <span>
            {fmtNumber(s.online)} / {fmtNumber(s.devices)} onlayn
          </span>
          <b style={{ color: p !== null ? shareColor(p) : undefined, fontSize: "1.25rem" }}>{p !== null ? fmtPercent(p) : "—"}</b>
        </div>
        <div style={{ marginTop: 8 }}>
          <SplitBar parts={splitParts(s)} />
        </div>
      </div>
      <div className="tiles tiles--2">
        <div className="tile tile--flat">
          <span className="tile-label">Aloqa yo'q</span>
          <span className="tile-value">{fmtNumber(s.no_connection)}</span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">O'chiq</span>
          <span className="tile-value">{fmtNumber(s.offline)}</span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Xavflar</span>
          <span className="tile-value" style={s.open_alerts ? { color: "var(--error)" } : undefined}>
            {fmtNumber(s.open_alerts)}
          </span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Buzuq</span>
          <span className="tile-value">{fmtNumber(s.broken)}</span>
        </div>
      </div>
      <div className="tile tile--flat">
        <span className="tile-label">Joylashuv</span>
        {c ? (
          <span className="mono">{c}</span>
        ) : (
          <span className="small">
            Belgilanmagan — xaritada tuman markazi yonida taxminiy ko'rsatilgan.{" "}
            <Link to={`/map${qs({ level: "school", id: s.id, layers: "s" })}`}>To'liq xaritada belgilash</Link>
          </span>
        )}
      </div>
      <div className="stack" style={{ gap: 8, marginTop: "auto" }}>
        <Link to={`/devices${qs({ level: "school", id: s.id })}`} className="btn detail__go">
          <Ic name="monitor" size="xs" /> Kompyuterlari
        </Link>
        <Link to={`/explore${qs({ level: "school", id: s.id })}`} className="btn-ghost detail__go" style={{ marginTop: 0 }}>
          <Ic name="chart" size="xs" /> Batafsil statistika
        </Link>
      </div>
    </>
  );
}
