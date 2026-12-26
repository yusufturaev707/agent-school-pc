import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useAnalytics, useCatalog } from "../api/analytics";
import { qs } from "../api/client";
import { type GeoDevice, fetchGeoDevices, saveSchoolLocation } from "../api/geo";
import type { Level, NodeInfo } from "../api/types";
import { useCan } from "../auth/AuthContext";
import { SplitBar } from "../components/charts/SplitBar";
import { Ic } from "../components/Icon";
import type { MapInfo, MapLayers, MapSelection } from "../components/map/GeoMap";
import { usePageMeta } from "../components/PageMeta";
import { RangePicker } from "../components/RangePicker";
import { STATUS_META, StatusBadge } from "../components/Status";
import { Segmented, Stat, useToast } from "../components/ui";
import { BASEMAP_OPTIONS, useBasemap } from "../components/map/basemap";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { useRange } from "../hooks/useRange";
import { fmtAgo, fmtNumber, fmtUnit, isoDay } from "../lib/format";
import { addDays } from "../lib/range";

// MapLibre (~280 KB) faqat xarita ochilganda yuklanadi
const GeoMap = lazy(() => import("../components/map/GeoMap"));

/** rem -> px (interfeys asos o'lchami ekran kengligiga qarab o'zgaradi) */
const remPx = (rem: number) => rem * parseFloat(getComputedStyle(document.documentElement).fontSize || "16");

const LAYER_KEYS: { key: keyof MapLayers; code: string; label: string; icon: "map" | "school" | "monitor" }[] = [
  { key: "districts", code: "d", label: "Tumanlar", icon: "map" },
  { key: "schools", code: "s", label: "Maktablar", icon: "school" },
  { key: "devices", code: "c", label: "Kompyuterlar", icon: "monitor" },
];

/**
 * To'liq ekranli xarita: viloyat -> tuman -> maktab -> kompyuter. Ko'rsatkich katalogdan tanlanadi
 * (dinamik), maktab va kompyuter qatlamlari yoqiladi/o'chiriladi, 2D yoki 3D ko'rinish.
 * Holat URL'da — havolani yuborsangiz aynan shu ko'rinish ochiladi.
 */
export function MapPage() {
  const [params, setParams] = useSearchParams();
  const [range, setRange] = useRange("7d");
  const catalog = useCatalog();
  const canLocate = useCan()("schools.location");
  const [toast, showToast] = useToast();

  const level = (params.get("level") as Level) || "republic";
  const id = params.get("id");
  const metricId = params.get("metric") || "online_pct";
  const mode = params.get("mode") === "3d" ? "3d" : "2d";
  const layerCodes = params.get("layers") ?? "s";
  const layers: MapLayers = { districts: layerCodes.includes("d"), schools: layerCodes.includes("s"), devices: layerCodes.includes("c") };

  const set = (patch: Record<string, string | null>) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        for (const [k, v] of Object.entries(patch)) v === null ? n.delete(k) : n.set(k, v);
        return n;
      },
      { replace: true },
    );
  const setFocus = (lvl: Level, nodeId: string | number | null) => {
    set({ level: lvl === "republic" ? null : lvl, id: nodeId === null ? null : String(nodeId) });
  };

  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs({ level: level === "republic" ? undefined : level, id })}`);
  usePageMeta({ title: "Xarita", crumbs: [] });

  const metric = catalog?.metrics.find((m) => m.id === metricId) ?? { id: metricId, label: "Onlayn ulushi", unit: "percent", source: "devices" };
  const source = catalog?.sources.find((s) => s.id === metric.source);
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));

  const [selected, setSelected] = useState<MapSelection | null>(null);
  const [picking, setPicking] = useState<number | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [info, setInfo] = useState<MapInfo | null>(null);
  const [panelOpen, setPanelOpen] = useState(() => window.innerWidth >= 900);
  useReloadOnLive(
    useCallback(() => setReloadKey((k) => k + 1), []),
    30_000,
  );

  const onSelect = (s: MapSelection | null) => {
    setPicking(null);
    if (s?.kind === "region") setFocus("region", s.id);
    if (s?.kind === "district") setFocus("district", s.id);
    setSelected(s);
  };

  const pick = useMemo(() => {
    if (picking === null) return null;
    return (lng: number, lat: number) => {
      saveSchoolLocation(picking, Math.round(lat * 1e6) / 1e6, Math.round(lng * 1e6) / 1e6).then(
        () => {
          showToast("Maktab joylashuvi saqlandi");
          setPicking(null);
          setReloadKey((k) => k + 1);
          setSelected((s) => (s?.kind === "school" ? { ...s, approx: false, school: { ...s.school, latitude: lat, longitude: lng } } : s));
        },
        (e: Error) => showToast(e.message),
      );
    };
  }, [picking, showToast]);

  const metricGroups = useMemo(() => {
    if (!catalog) return [];
    return catalog.sources.map((s) => ({ source: s, metrics: catalog.metrics.filter((m) => m.source === s.id) })).filter((g) => g.metrics.length > 0);
  }, [catalog]);

  const path = node.data?.path ?? [];
  const [basemap, setBasemap] = useBasemap(); // brauzerda saqlanadi (URL'ga emas — shaxsiy afzallik)
  const toggleLayer = (code: string) => set({ layers: layerCodes.includes(code) ? layerCodes.replace(code, "") : layerCodes + code });

  return (
    <div className="mappage">
      <Suspense fallback={<div className="geomap geomap--loading">Xarita yuklanmoqda…</div>}>
        <GeoMap
          focus={{ level, id }}
          metric={{ id: metric.id, label: metric.label, unit: metric.unit }}
          from={from}
          to={to}
          layers={layers}
          mode={mode}
          selected={selected}
          onSelect={onSelect}
          picking={pick}
          reloadKey={reloadKey}
          onInfo={setInfo}
          padLeft={panelOpen && window.innerWidth > 720 ? remPx(22) : 0}
        />
      </Suspense>

      <button
        className="map-fab icon-btn"
        onClick={() => setPanelOpen((o) => !o)}
        aria-expanded={panelOpen}
        aria-label="Xarita sozlamalari"
        title="Xarita sozlamalari"
      >
        <Ic name={panelOpen ? "close" : "layers"} />
      </button>

      {panelOpen && (
        <aside className="map-panel" aria-label="Xarita sozlamalari">
          <nav className="map-crumbs" aria-label="Joylashuv">
            <button className="text-btn" onClick={() => setFocus("republic", null)} aria-current={level === "republic" ? "page" : undefined}>
              O'zbekiston
            </button>
            {path
              .filter((p) => p.level !== "republic")
              .map((p) => (
                <span key={p.level + p.id}>
                  <Ic name="chevron" size="xs" />
                  <button className="text-btn" onClick={() => setFocus(p.level, p.id)} aria-current={p.level === level ? "page" : undefined}>
                    {p.name}
                  </button>
                </span>
              ))}
          </nav>

          <label className="field">
            <span>Ko'rsatkich</span>
            <select value={metric.id} onChange={(e) => set({ metric: e.target.value })}>
              {metricGroups.map((g) => (
                <optgroup key={g.source.id} label={g.source.label}>
                  {g.metrics.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.label}
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>
          </label>

          <div className="field">
            <span>Davr</span>
            {source?.snapshot ? (
              <p className="muted small">Bu ko'rsatkich — hozirgi holat (davr ta'sir qilmaydi)</p>
            ) : (
              <RangePicker value={range.key} onChange={setRange} />
            )}
          </div>

          <div className="field">
            <span>Qatlamlar</span>
            <div className="chips">
              {LAYER_KEYS.map((l) => (
                <button key={l.key} type="button" className="filter-chip" aria-pressed={layers[l.key]} onClick={() => toggleLayer(l.code)}>
                  {layers[l.key] ? <Ic name="check" size="xs" /> : <Ic name={l.icon} size="xs" />}
                  {l.label}
                </button>
              ))}
            </div>
          </div>

          <div className="field">
            <span>Ko'rinish</span>
            <Segmented
              value={mode}
              onChange={(m) => set({ mode: m === "3d" ? "3d" : null })}
              label="2D yoki 3D"
              options={[
                { key: "2d", label: "2D xarita" },
                { key: "3d", label: "3D hajmli", title: "Balandlik — tanlangan ko'rsatkich; o'ng tugma yoki Ctrl bilan suring — burish" },
              ]}
            />
          </div>

          <div className="field">
            <span>Asos xarita</span>
            <Segmented value={basemap} onChange={setBasemap} label="Asos xarita" options={BASEMAP_OPTIONS} />
          </div>

          {info && (info.approx > 0 || info.unmatched.length > 0 || info.hidden > 0) && (
            <div className="map-note">
              {info.approx > 0 && (
                <p>
                  <Ic name="alert" size="xs" /> {fmtNumber(info.approx)} ta maktabning joylashuvi kiritilmagan — tuman markazi atrofida taxminiy ko'rsatildi.
                  {canLocate ? ' Maktabni bosing va "Joylashuvni belgilash"ni tanlang.' : ""}
                </p>
              )}
              {info.unmatched.length > 0 && (
                <p title={info.unmatched.map((d) => d.name).join(", ")}>
                  <Ic name="alert" size="xs" /> {fmtNumber(info.unmatched.length)} ta tuman xaritadagi chegaraga bog'lanmadi (kod yoki nom mos emas):{" "}
                  {info.unmatched
                    .slice(0, 4)
                    .map((d) => d.name)
                    .join(", ")}
                  {info.unmatched.length > 4 ? "…" : ""}
                </p>
              )}
            </div>
          )}
        </aside>
      )}

      {picking !== null && (
        <div className="map-banner" role="status">
          <Ic name="map" size="s" /> Xaritada maktab joylashgan nuqtani bosing
          <button className="text-btn" onClick={() => setPicking(null)}>
            Bekor qilish
          </button>
        </div>
      )}

      {selected && (
        <MapDetail
          sel={selected}
          onClose={() => {
            setSelected(null);
            setPicking(null);
          }}
          onPick={(sid) => setPicking(sid)}
          onClearLocation={(sid) =>
            saveSchoolLocation(sid, null, null).then(
              () => {
                showToast("Joylashuv o'chirildi");
                setReloadKey((k) => k + 1);
                setSelected((s) => (s?.kind === "school" ? { ...s, approx: true, school: { ...s.school, latitude: null, longitude: null } } : s));
              },
              (e: Error) => showToast(e.message),
            )
          }
          onSelectDevice={(d) => setSelected({ kind: "device", device: d, school: selected.kind === "school" ? selected.school : undefined })}
          reloadKey={reloadKey}
        />
      )}
      {toast}
    </div>
  );
}

/** O'ng tomondagi tafsilot paneli (xarita ostida qolmaydi, xarita bilan ishlash davom etadi). */
function MapDetail({
  sel,
  onClose,
  onPick,
  onClearLocation,
  onSelectDevice,
  reloadKey,
}: {
  sel: MapSelection;
  onClose: () => void;
  onPick: (schoolId: number) => void;
  onClearLocation: (schoolId: number) => void;
  onSelectDevice: (d: GeoDevice) => void;
  reloadKey: number;
}) {
  const canLocate = useCan()("schools.location");
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const area = sel.kind === "region" || sel.kind === "district" ? { level: sel.kind, id: sel.id } : null;
  const stats = useAnalytics(area ? { metrics: ["devices", "online", "no_connection", "offline", "broken", "open_alerts"] } : null, area ?? {}, reloadKey);
  const v = stats.data?.rows[0]?.values ?? [];
  const num = (i: number) => v[i] ?? 0;

  const schoolId = sel.kind === "school" ? sel.school.id : null;
  const [devs, setDevs] = useState<GeoDevice[] | null>(null);
  useEffect(() => {
    if (schoolId === null) return;
    let alive = true;
    setDevs(null);
    fetchGeoDevices([schoolId]).then(
      (d) => alive && setDevs(d),
      () => alive && setDevs([]),
    );
    return () => {
      alive = false;
    };
  }, [schoolId, reloadKey]);

  const title = sel.kind === "school" ? sel.school.name : sel.kind === "device" ? sel.device.hostname : sel.name;
  const kindLabel = { region: "Viloyat", district: "Tuman", school: "Maktab", device: "Kompyuter" }[sel.kind];

  return (
    <aside className="map-detail" aria-label={title}>
      <header className="map-detail__head">
        <div>
          <span className="muted small">{kindLabel}</span>
          <h2>{title}</h2>
        </div>
        <button className="icon-btn" onClick={onClose} aria-label="Yopish">
          <Ic name="close" />
        </button>
      </header>

      {area && (
        <div className={stats.loading ? "map-detail__body is-loading" : "map-detail__body"}>
          <div className="stat-strip stat-strip--2">
            <Stat label="Kompyuterlar" value={fmtNumber(num(0))} sub={num(4) ? `${fmtNumber(num(4))} tasi nosoz` : undefined} />
            <Stat
              label="Onlayn"
              value={fmtNumber(num(1))}
              color={STATUS_META.online.color}
              sub={num(0) ? fmtUnit((num(1) / num(0)) * 100, "percent") : undefined}
            />
            <Stat label="Aloqa yo'q" value={fmtNumber(num(2))} color={STATUS_META.no_connection.color} />
            <Stat label="O'chiq" value={fmtNumber(num(3))} color={STATUS_META.offline.color} />
          </div>
          <SplitBar
            parts={(["online", "no_connection", "offline"] as const).map((s, i) => ({
              key: s,
              label: STATUS_META[s].label,
              value: num(i + 1),
              color: STATUS_META[s].color,
            }))}
          />
          <p className="muted small">Ochiq ogohlantirishlar: {fmtNumber(num(5))}</p>
          <div className="map-detail__actions">
            <Link className="btn btn-tonal btn-sm" to={`/explore${qs({ level: area.level, id: area.id })}`}>
              <Ic name="table" size="xs" /> Jadvalda ko'rish
            </Link>
            <Link className="btn-ghost btn btn-sm" to={`/devices${qs({ level: area.level, id: area.id })}`}>
              <Ic name="monitor" size="xs" /> Kompyuterlar
            </Link>
          </div>
        </div>
      )}

      {sel.kind === "school" && (
        <div className="map-detail__body">
          <div className="stat-strip stat-strip--2">
            <Stat
              label="Kompyuterlar"
              value={fmtNumber(sel.school.devices)}
              sub={sel.school.broken ? `${fmtNumber(sel.school.broken)} tasi nosoz` : undefined}
            />
            <Stat label="Onlayn" value={fmtNumber(sel.school.online)} color={STATUS_META.online.color} />
            <Stat label="Aloqa yo'q" value={fmtNumber(sel.school.no_connection)} color={STATUS_META.no_connection.color} />
            <Stat label="O'chiq" value={fmtNumber(sel.school.offline)} color={STATUS_META.offline.color} />
          </div>
          <div className={sel.approx ? "map-loc map-loc--approx" : "map-loc"}>
            <Ic name={sel.approx ? "alert" : "map"} size="s" />
            {sel.approx ? (
              <span>Joylashuv kiritilmagan — xaritada taxminiy (tuman markazi atrofida).</span>
            ) : (
              <span>
                Joylashuv: {sel.school.latitude?.toFixed(5)}, {sel.school.longitude?.toFixed(5)}
              </span>
            )}
          </div>
          <div className="map-detail__actions">
            {canLocate && (
              <button className="btn btn-tonal btn-sm" onClick={() => onPick(sel.school.id)}>
                <Ic name="map" size="xs" /> {sel.approx ? "Joylashuvni belgilash" : "Joylashuvni o'zgartirish"}
              </button>
            )}
            {canLocate && !sel.approx && (
              <button className="text-btn" onClick={() => onClearLocation(sel.school.id)}>
                O'chirish
              </button>
            )}
            <Link className="text-btn" to={`/explore${qs({ level: "school", id: sel.school.id })}`}>
              Maktab sahifasi
            </Link>
          </div>
          <h3>Kompyuterlar</h3>
          {devs === null ? (
            <p className="muted">Yuklanmoqda…</p>
          ) : devs.length === 0 ? (
            <p className="muted">Bu maktabda kompyuter ro'yxatdan o'tmagan</p>
          ) : (
            <ul className="map-devices">
              {devs.map((d) => (
                <li key={d.id}>
                  <button type="button" onClick={() => onSelectDevice(d)}>
                    <b>{d.hostname}</b>
                    <StatusBadge status={d.status} />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {sel.kind === "device" && (
        <div className="map-detail__body">
          <dl className="kv">
            <dt>Holat</dt>
            <dd>
              <StatusBadge status={sel.device.status} />
            </dd>
            <dt>Texnik holat</dt>
            <dd>{sel.device.condition === "broken" ? "Nosoz" : "Ishchi"}</dd>
            <dt>Oxirgi aloqa</dt>
            <dd>{fmtAgo(sel.device.last_seen_at)}</dd>
            {sel.school && (
              <>
                <dt>Maktab</dt>
                <dd>{sel.school.name}</dd>
              </>
            )}
          </dl>
          <div className="map-detail__actions">
            <Link className="btn btn-tonal btn-sm" to={`/devices/${sel.device.id}`}>
              <Ic name="monitor" size="xs" /> Kompyuter kartochkasi
            </Link>
          </div>
        </div>
      )}
    </aside>
  );
}
