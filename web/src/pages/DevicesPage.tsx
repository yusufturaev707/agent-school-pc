import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, qs, qsMulti } from "../api/client";
import type { DevicePoints, DeviceRow, Facet, FacetValue, NodeInfo, Page } from "../api/types";
import { Card } from "../components/Card";
import { type DeviceSort, DeviceTable } from "../components/DeviceTable";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { ConditionBadge, STATUS_META, StatusBadge } from "../components/Status";
import { Segmented, Sheet, Stat, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { downloadCsv } from "../lib/csv";
import { fmtAgo, fmtDateTime, fmtNumber, fmtPercent } from "../lib/format";
import { DISK_TYPE_LABEL, FACET_IDS, FACETS, FIXED_ORDER, GPU_TYPE_LABEL, UNKNOWN_KEYS, fmtDiskGb, isOutdatedGen } from "../lib/hardware";
import { OS_LABEL } from "../lib/labels";

// MapLibre (~280 KB) faqat xarita ko'rinishida yuklanadi
const DeviceMap = lazy(() => import("../components/map/DeviceMap"));

type View = "both" | "map" | "table";
const VIEWS: { key: View; label: string }[] = [
  { key: "both", label: "Ikkalasi" },
  { key: "map", label: "Xarita" },
  { key: "table", label: "Jadval" },
];
const SORTS = new Set<DeviceSort>(["", "hostname", "school", "last_seen", "ip", "cpu", "ram", "disk"]);
const EXPORT_MAX = 50_000; // server bilan bir xil (api.maxExportRows)

/**
 * Kompyuterlar: uskuna va holat bo'yicha filtrlar (bir bo'lim ichida bir nechta qiymat — YOKI,
 * bo'limlar orasida — VA), xarita va jadval, CSV eksport. Barcha holat URL'da — havolani yuborsangiz
 * aynan shu tanlov ochiladi. Raqamlar serverdan (GET /api/devices/facets), jonli yangilanadi.
 */
export function DevicesPage() {
  const [params, setParams] = useSearchParams();
  const [toast, showToast] = useToast();
  const scope = { level: params.get("level"), id: params.get("id") };
  const view = (VIEWS.some((v) => v.key === params.get("view")) ? params.get("view") : "both") as View;
  const sortParam = (params.get("sort") ?? "") as DeviceSort;
  const sort = SORTS.has(sortParam) ? sortParam : "";

  // Tanlangan filtrlar: {cpu_vendor: ["Intel", "AMD"], ...}
  const selected = useMemo(() => {
    const out: Record<string, string[]> = {};
    for (const id of FACET_IDS) {
      const vals = params.getAll(id).filter(Boolean);
      if (vals.length) out[id] = vals;
    }
    return out;
  }, [params]);

  // Qidiruv: yozib bo'lgach 300ms dan keyin so'rov
  const [search, setSearch] = useState(params.get("q") ?? "");
  useEffect(() => {
    const t = window.setTimeout(() => {
      const v = search.trim();
      if (v !== (params.get("q") ?? "")) update((p) => (v ? p.set("q", v) : p.delete("q")));
    }, 300);
    return () => window.clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);
  const q = params.get("q") ?? "";

  const update = (fn: (p: URLSearchParams) => void) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        fn(n);
        return n;
      },
      { replace: true },
    );

  const filter = { ...scope, ...selected, q };
  const filterQs = qsMulti(filter);

  // Jonli yangilanish (to'xtatib qo'yish mumkin — masalan, jadvalni diqqat bilan ko'rib chiqishda)
  const [live, setLive] = useState(true);
  const [nonce, setNonce] = useState(0);
  useReloadOnLive(
    useCallback(() => live && setNonce((n) => n + 1), [live]),
    20_000,
  );

  const facets = useApi<{ facets: Facet[] }>(`/api/devices/facets${filterQs}${filterQs ? "&" : "?"}_=${nonce}`);
  const points = useApi<DevicePoints>(view !== "table" ? `/api/devices/points${filterQs}${filterQs ? "&" : "?"}_=${nonce}` : null);
  const scopeTotal = useApi<Page<DeviceRow>>(`/api/devices${qs({ ...scope, page_size: 1, _: nonce })}`);
  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs(scope)}`);
  const [chosen, setChosen] = useState<DeviceRow | null>(null);
  const [panelOpen, setPanelOpen] = useState(() => !window.matchMedia("(max-width: 900px)").matches);

  usePageMeta({
    title: "Kompyuterlar",
    crumbs: (node.data?.path ?? []).map((p) => ({ label: p.name, to: `/devices${qs({ level: p.level, id: p.id })}` })),
  });

  const facetById = useMemo(() => new Map((facets.data?.facets ?? []).map((f) => [f.id, f])), [facets.data]);

  // Faset raqamlaridan natija bo'yicha sonlar: bo'lim o'z tanlovisiz sanalgani uchun, tanlov bo'lsa —
  // faqat tanlangan qiymatlar yig'iladi (natijadagi kompyuterlar soni bilan aynan mos keladi)
  const sumWhere = (id: string, pred: (v: FacetValue) => boolean) => {
    const f = facetById.get(id);
    if (!f) return null;
    const sel = selected[id];
    return f.values.filter((v) => (!sel || sel.includes(v.key)) && pred(v)).reduce((a, v) => a + v.count, 0);
  };
  const found = sumWhere("status", () => true);
  const online = sumWhere("status", (v) => v.key === "online");
  const noConn = sumWhere("status", (v) => v.key === "no_connection");
  const outdated = sumWhere("cpu_gen", (v) => isOutdatedGen(v.key));
  const withCamera = sumWhere("camera", (v) => v.key === "yes");
  const cameraKnown = sumWhere("camera", (v) => v.key !== "unknown");
  const pct = (n: number | null, of: number | null) => (n !== null && of ? fmtPercent((n / of) * 100) : "—");

  const toggle = (id: string, key: string) =>
    update((p) => {
      const cur = p.getAll(id);
      p.delete(id);
      const next = cur.includes(key) ? cur.filter((k) => k !== key) : [...cur, key];
      next.forEach((k) => p.append(id, k));
      if (id === "region") p.delete("district"); // boshqa hudud tumanlari tanlovda qolib ketmasin
    });
  const clearAll = () => {
    setSearch("");
    update((p) => [...FACET_IDS, "q"].forEach((k) => p.delete(k)));
  };

  const labelOf = (id: string, key: string) => {
    if (id === "status") return STATUS_META[key as keyof typeof STATUS_META]?.label ?? key;
    return facetById.get(id)?.values.find((v) => v.key === key)?.label ?? key;
  };
  const chips = [
    ...Object.entries(selected).flatMap(([id, keys]) => keys.map((key) => ({ id, key, title: facetById.get(id)?.label ?? id, value: labelOf(id, key) }))),
    ...(q ? [{ id: "q", key: q, title: "Qidiruv", value: q }] : []),
  ];

  // ---------------------------------------------------------------- CSV
  const [exporting, setExporting] = useState(false);
  const exportCsv = async () => {
    setExporting(true);
    try {
      const page = await api<Page<DeviceRow>>(`/api/devices${qsMulti({ ...filter, sort, export: "1", page_size: EXPORT_MAX })}`);
      downloadCsv(
        "kompyuterlar.csv",
        ["Kompyuter", "Holat", "Maktab", "Tuman", "Hudud", "Operatsion tizim", "Protsessor ishlab chiqaruvchisi", "Protsessor", "Protsessor avlodi", "Videokarta", "Videokarta turi", "RAM (GB)", "RAM turi", "Disk turi", "Disk (GB)", "Kamera", "Ichki IP", "Tashqi IP", "MAC manzil", "Oxirgi signal", "Agent versiyasi", "Kenglik", "Uzunlik"],
        page.items.map((d) => [
          d.hostname,
          STATUS_META[d.status].label,
          d.school_name,
          d.district_name,
          d.region_name,
          d.os_version || OS_LABEL[d.os],
          d.cpu_vendor,
          d.cpu_model,
          d.cpu_gen,
          d.gpu_model,
          GPU_TYPE_LABEL[d.gpu_type ?? ""] ?? "",
          d.ram_gb,
          d.ram_type,
          DISK_TYPE_LABEL[d.disk_type ?? ""] ?? "",
          d.disk_gb,
          d.has_camera == null ? "" : d.has_camera ? "Bor" : "Yo'q",
          d.local_ip ?? "",
          d.public_ip ?? "",
          d.mac ?? "",
          fmtDateTime(d.last_seen_at),
          d.agent_version,
          d.latitude?.toFixed(6),
          d.longitude?.toFixed(6),
        ]),
      );
      if (page.total > page.items.length) showToast(`Faqat birinchi ${fmtNumber(page.items.length)} ta yuklandi (jami ${fmtNumber(page.total)}). Filtr bilan toraytiring.`);
    } catch (e) {
      showToast((e as Error).message);
    } finally {
      setExporting(false);
    }
  };

  const nSel = chips.length;
  return (
    <div className="layout-2">
      <aside className={panelOpen ? "side facets" : "side facets is-collapsed"} aria-label="Filtrlar">
        <div className="facets__head">
          {/* Telefonda panel yig'iladi — natijalar filtrlar ostida qolib ketmasin */}
          <button className="facets__toggle" aria-expanded={panelOpen} onClick={() => setPanelOpen(!panelOpen)}>
            <h2>
              <Ic name="filter" size="s" /> Filtrlar {nSel > 0 && <span className="facet__n">{nSel}</span>}
            </h2>
            <Ic name="chevronDown" size="s" className="facets__chev" />
          </button>
          {nSel > 0 && (
            <button className="text-btn" onClick={clearAll}>
              Tozalash
            </button>
          )}
        </div>
        {facets.error && <p className="error" style={{ margin: "0 20px 12px" }}>{facets.error}</p>}
        {!facets.data && !facets.error && <p className="muted small" style={{ margin: "0 20px 12px" }}>Yuklanmoqda…</p>}
        {facets.data?.facets.map((f) => (
          <FacetBox key={f.id} facet={f} selected={selected[f.id] ?? []} onToggle={(key) => toggle(f.id, key)} />
        ))}
      </aside>

      <div className="main-col">
        <div className="page-head devices-head">
          <div className="active-filters">
            {chips.length === 0 && <span className="muted small">Filtr tanlanmagan — barcha kompyuterlar</span>}
            {chips.map((c) => (
              <button
                key={c.id + "=" + c.key}
                className="input-chip"
                onClick={() => (c.id === "q" ? setSearch("") : toggle(c.id, c.key))}
                title="Filtrni olib tashlash"
              >
                <b>{c.title}:</b> <span>{c.value}</span> <Ic name="close" size="xs" />
              </button>
            ))}
          </div>
          <div className="row row--wrap" style={{ gap: 8 }}>
            <button className={live ? "btn-tonal btn-sm" : "btn-ghost btn-sm"} aria-pressed={live} onClick={() => setLive(!live)} title="Holatlar WebSocket orqali jonli yangilanadi">
              <span className={live ? "pulse" : "pulse is-paused"} /> {live ? "Jonli" : "To'xtatilgan"}
            </button>
            <Segmented small label="Ko'rinish" value={view} options={VIEWS} onChange={(v) => update((p) => (v === "both" ? p.delete("view") : p.set("view", v)))} />
          </div>
        </div>

        <section className="stat-strip" aria-live="polite">
          <Stat label="Topildi" value={found === null ? "…" : fmtNumber(found)} sub={scopeTotal.data ? `${pct(found, scopeTotal.data.total)} · jami ${fmtNumber(scopeTotal.data.total)} tadan` : undefined} />
          <Stat label="Onlayn" color={STATUS_META.online.color} value={online === null ? "…" : fmtNumber(online)} sub={pct(online, found)} />
          <Stat label="Aloqa yo'q" color={STATUS_META.no_connection.color} value={noConn === null ? "…" : fmtNumber(noConn)} sub={pct(noConn, found)} />
          <Stat
            label="Eskirgan protsessor"
            value={outdated === null ? "…" : fmtNumber(outdated)}
            sub={<span title="Windows 11 talabiga mos kelmaydi: Intel Core 7-avlod va undan eski, Core 2; AMD Ryzen 1000 va undan oldingilar">{pct(outdated, found)} · ≤7-avlod</span>}
          />
          <Stat label="Kamera bor" value={withCamera === null ? "…" : fmtNumber(withCamera)} sub={cameraKnown ? `${pct(withCamera, cameraKnown)} tekshirilganlardan` : "Agentlar hali tekshirmagan"} />
        </section>

        {view !== "table" && (
          <section className="map-card">
            <div className="map-card__bar">
              <span className="map-card__title">
                Kompyuterlar xaritada{" "}
                {points.data && (
                  <span className="muted" style={{ fontWeight: 400 }}>
                    · {fmtNumber(points.data.located)} ta, {fmtNumber(points.data.items.length)} ta maktabda
                  </span>
                )}
              </span>
              <span className="legend">
                {(["online", "no_connection", "offline"] as const).map((s) => (
                  <span key={s}>
                    <i className="sw" style={{ background: STATUS_META[s].color }} />
                    {STATUS_META[s].label}
                  </span>
                ))}
              </span>
            </div>
            <div className="devmap-box">
              {points.error ? (
                <p className="error" style={{ padding: 16 }}>{points.error}</p>
              ) : (
                <Suspense fallback={<p className="muted" style={{ padding: 16 }}>Xarita yuklanmoqda…</p>}>
                  <DeviceMap points={points.data?.items ?? []} onPick={(id) => update((p) => (p.set("level", "school"), p.set("id", String(id))))} />
                </Suspense>
              )}
            </div>
            {points.data && points.data.unlocated > 0 && (
              <p className="map-card__note muted small">
                <Ic name="alert" size="xs" /> {fmtNumber(points.data.unlocated)} ta kompyuter joylashuvi kiritilmagan maktablarda — xaritada ko'rinmaydi.{" "}
                <Link to="/map">Maktab joylashuvini belgilash</Link>
              </p>
            )}
            <p className="map-card__note muted small">Rang — maktabdagi ko'pchilik kompyuterlar holati. Nuqtani bosing — maktab ma'lumoti.</p>
          </section>
        )}

        {view !== "map" && (
          <Card
            title="Kompyuterlar ro'yxati"
            subtitle="Qatorni bosing — tezkor ko'rish; nomini bosing — to'liq kartochka"
            actions={
              <div className="row row--wrap" style={{ gap: 8 }}>
                <label className="search devices-search">
                  <Ic name="search" size="s" />
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Nomi, IP yoki MAC…" aria-label="Kompyuter nomi, IP yoki MAC manzili bo'yicha qidirish" title="Kompyuter nomi, ichki yoki tashqi IP (boshidan: 192.168.1.), MAC (ajratgichsiz ham: e89c25) yoki Machine UUID" />
                </label>
                <button className="btn-ghost btn-sm" onClick={exportCsv} disabled={exporting || found === 0} title={`Filtrga mos kompyuterlar (ko'pi bilan ${fmtNumber(EXPORT_MAX)} ta)`}>
                  <Ic name="download" size="xs" /> {exporting ? "Tayyorlanmoqda…" : "CSV"}
                </button>
              </div>
            }
          >
            <DeviceTable
              hardware
              filter={filter}
              sort={sort}
              onSort={(s) => update((p) => (s && s !== "school" ? p.set("sort", s) : p.delete("sort")))}
              onSelect={setChosen}
              selected={chosen?.id}
              reloadKey={nonce}
            />
          </Card>
        )}
      </div>

      {chosen && <DeviceSheet device={chosen} onClose={() => setChosen(null)} />}
      {toast}
    </div>
  );
}

// ---------------------------------------------------------------- faset bo'limi

function sortValues(id: string, values: FacetValue[]): FacetValue[] {
  const order = FACETS[id]?.order ?? "count";
  const known = values.filter((v) => !UNKNOWN_KEYS.has(v.key));
  const unknown = values.filter((v) => UNKNOWN_KEYS.has(v.key));
  const fixed = FIXED_ORDER[id];
  switch (order) {
    case "fixed":
      known.sort((a, b) => (fixed?.indexOf(a.key) ?? 0) - (fixed?.indexOf(b.key) ?? 0));
      break;
    case "label":
      known.sort((a, b) => a.label.localeCompare(b.label, "uz"));
      break;
    case "num":
      known.sort((a, b) => Number(a.key) - Number(b.key));
      break;
    case "gen": // meta: "Intel:0018" — ishlab chiqaruvchi, so'ng yangisidan eskisiga
      known.sort((a, b) => {
        const [va, sa] = (a.meta ?? ":").split(":");
        const [vb, sb] = (b.meta ?? ":").split(":");
        return va.localeCompare(vb) || Number(sb) - Number(sa);
      });
      break;
    default: // server tartibi: ko'pidan ozga
  }
  return [...known, ...unknown];
}

function FacetBox({ facet, selected, onToggle }: { facet: Facet; selected: string[]; onToggle: (key: string) => void }) {
  const meta = FACETS[facet.id] ?? { icon: "filter" as const };
  const [open, setOpen] = useState(() => selected.length > 0 || (!!meta.open && !window.matchMedia("(max-width: 900px)").matches));
  const [term, setTerm] = useState("");
  const [all, setAll] = useState(false);

  const values = sortValues(facet.id, facet.values);
  const t = term.trim().toLowerCase();
  const matched = t ? values.filter((v) => v.label.toLowerCase().includes(t)) : values;
  const limit = meta.limit && !all && !t ? meta.limit : Infinity;
  const shown = matched.slice(0, limit);
  for (const v of matched) if (selected.includes(v.key) && !shown.includes(v)) shown.push(v); // tanlangan har doim ko'rinadi
  const hidden = matched.length - shown.length + (t ? 0 : facet.more);
  const swatch = (key: string) => (facet.id === "status" ? STATUS_META[key as keyof typeof STATUS_META]?.color : undefined);
  const label = (v: FacetValue) => (facet.id === "status" ? STATUS_META[v.key as keyof typeof STATUS_META]?.label ?? v.label : v.label);

  return (
    <details className="facet" open={open} onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary>
        <Ic name={meta.icon} size="s" />
        {facet.label}
        {selected.length > 0 && <span className="facet__n">{selected.length}</span>}
      </summary>
      <div className="facet__body">
        {meta.search && values.length > (meta.limit ?? 8) && (
          <input className="facet__search" type="search" placeholder="Qidirish…" value={term} onChange={(e) => setTerm(e.target.value)} aria-label={`${facet.label} bo'yicha qidirish`} />
        )}
        {shown.map((v) => (
          <label key={v.key} className={v.count === 0 && !selected.includes(v.key) ? "check is-zero" : "check"} title={label(v)}>
            <input type="checkbox" checked={selected.includes(v.key)} onChange={() => onToggle(v.key)} />
            {swatch(v.key) && <i className="sw" style={{ background: swatch(v.key) }} />}
            <span className={UNKNOWN_KEYS.has(v.key) ? "muted" : undefined}>{label(v)}</span>
            <em>{fmtNumber(v.count)}</em>
          </label>
        ))}
        {matched.length === 0 && <p className="muted small" style={{ padding: "4px 8px" }}>{t ? "Topilmadi" : "Ma'lumot yo'q"}</p>}
        {hidden > 0 && !all && (
          <button className="text-btn facet__more" onClick={() => setAll(true)}>
            Yana {fmtNumber(hidden)} ta
          </button>
        )}
        {all && facet.more > 0 && <p className="muted small" style={{ padding: "4px 8px" }}>Eng ko'p uchraydigan {fmtNumber(facet.values.length)} tasi ko'rsatildi — qolganini qidiruv bilan toping.</p>}
      </div>
    </details>
  );
}

// ---------------------------------------------------------------- tezkor ko'rish

function DeviceSheet({ device: d, onClose }: { device: DeviceRow; onClose: () => void }) {
  return (
    <Sheet
      title={d.hostname}
      onClose={onClose}
      footer={
        <>
          <Link className="btn" to={`/devices/${d.id}`}>
            <Ic name="external" size="xs" /> Kartochkani ochish
          </Link>
          <button className="btn-ghost" onClick={onClose}>
            Yopish
          </button>
        </>
      }
    >
      <div className="row row--wrap">
        <StatusBadge status={d.status} />
        <ConditionBadge condition={d.condition} />
      </div>
      <dl className="kv">
        <dt>Maktab</dt>
        <dd>
          {d.school_name}
          <div className="sub">{[d.district_name, d.region_name].filter(Boolean).join(", ")}</div>
        </dd>
        <dt>Oxirgi aloqa</dt>
        <dd>{fmtAgo(d.last_seen_at)}</dd>
        <dt>Ichki IP</dt>
        <dd className="mono">{d.local_ip ?? <span className="muted">Aniqlanmagan</span>}</dd>
        <dt>Tashqi IP</dt>
        <dd className="mono">{d.public_ip ?? <span className="muted">Aniqlanmagan</span>}</dd>
        <dt>MAC manzil</dt>
        <dd className="mono">{d.mac ?? <span className="muted">Aniqlanmagan</span>}</dd>
        <dt>Operatsion tizim</dt>
        <dd>{d.os_version || OS_LABEL[d.os]}</dd>
        <dt>Protsessor</dt>
        <dd>
          {d.cpu_model ? `${d.cpu_vendor && !d.cpu_model.startsWith(d.cpu_vendor) ? d.cpu_vendor + " " : ""}${d.cpu_model}` : "—"}
          {d.cpu_gen && <div className="sub">{d.cpu_gen}</div>}
        </dd>
        <dt>Videokarta</dt>
        <dd>
          {d.gpu_model || "—"}
          {d.gpu_type && <div className="sub">{GPU_TYPE_LABEL[d.gpu_type]}</div>}
        </dd>
        <dt>RAM</dt>
        <dd>{d.ram_gb != null ? `${d.ram_gb} GB ${d.ram_type ?? ""}` : "—"}</dd>
        <dt>Disk</dt>
        <dd>{d.disk_type || d.disk_gb != null ? `${DISK_TYPE_LABEL[d.disk_type ?? ""] ?? "Turi noma'lum"} · ${fmtDiskGb(d.disk_gb)}` : "—"}</dd>
        <dt>Kamera</dt>
        <dd>{d.has_camera == null ? <span className="muted">Agent tekshirmagan</span> : d.has_camera ? "Bor" : "Yo'q"}</dd>
        <dt>Agent versiyasi</dt>
        <dd className="mono">{d.agent_version ?? "—"}</dd>
      </dl>
    </Sheet>
  );
}
