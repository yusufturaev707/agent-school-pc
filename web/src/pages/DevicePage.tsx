import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { api, qs } from "../api/client";
import type {
  Alert,
  AppSession,
  AppUsage,
  Component,
  Device,
  Peripheral,
  PeripheralBus,
  PeripheralKind,
  PeripheralsData,
  Software,
  SoftwareChange,
  Timeline as TimelineData,
  UptimeBucket,
} from "../api/types";
import { useCan } from "../auth/AuthContext";
import { AppIcon, BrandIcon, DeviceIconsProvider } from "../components/AppIcon";
import { Card } from "../components/Card";
import { Ic, type IconName } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { ColumnChart } from "../components/charts/ColumnChart";
import { DayJournal, DayTimeline, dayWindow, POWER_META } from "../components/charts/DayTimeline";
import { Timeline, TimelineTable } from "../components/charts/Timeline";
import { RangePicker } from "../components/RangePicker";
import { StatTile } from "../components/StatTile";
import { ConditionBadge, Icon, isOnSegment, Legend, SEGMENT_META, StatusBadge } from "../components/Status";
import { useApi } from "../hooks/useApi";
import { useLiveStatus } from "../hooks/LiveStatus";
import { rangeQuery, useRange } from "../hooks/useRange";
import { appLabel, appMeta, CATEGORY_META, WATCH_CATEGORIES, type AppCategory } from "../lib/apps";
import { fmtAgo, fmtBytes, fmtDate, fmtDateTime, fmtDayShort, fmtDuration, fmtMonth, fmtNumber, fmtTime, isoDay, toHours } from "../lib/format";
import { vendorBrand } from "../lib/brands";
import { cleanModel, DISK_TYPE_LABEL, diskVendor } from "../lib/hardware";
import { ALERT_LABEL, COMPONENT_LABEL, OS_LABEL } from "../lib/labels";
import { addDays, rangeDays, type DateRange } from "../lib/range";

type Tab = "day" | "period" | "hardware" | "peripherals" | "software" | "manage";
const TABS: { key: Tab; label: string; icon: IconName }[] = [
  { key: "day", label: "Kun xronologiyasi", icon: "clock" },
  { key: "period", label: "Davr statistikasi", icon: "chart" },
  { key: "hardware", label: "Uskunalar", icon: "cpu" },
  { key: "peripherals", label: "Tashqi qurilmalar", icon: "usb" },
  { key: "software", label: "Dasturlar", icon: "apps" },
  { key: "manage", label: "Boshqaruv", icon: "wrench" },
];
const isTab = (v: string | null): v is Tab => TABS.some((t) => t.key === v);

type HardwareData = { components: Component[]; alerts: Alert[] };

export function DevicePage() {
  const { id = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const allowed = useCan();
  const tabs = TABS.filter(
    (t) => (t.key !== "software" || allowed("devices.software")) && (t.key !== "manage" || allowed("devices.edit", "devices.command", "devices.uninstall")),
  );
  const asked = params.get("tab");
  const tab: Tab = isTab(asked) && tabs.some((t) => t.key === asked) ? (asked as Tab) : "day";
  const setTab = (t: Tab) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        if (t === "day") n.delete("tab");
        else n.set("tab", t);
        return n;
      },
      { replace: true },
    );

  const device = useApi<Device>(`/api/devices/${id}`, { refreshMs: 60_000 });
  const hw = useApi<HardwareData>(`/api/devices/${id}/hardware`);
  const { overrides, reasons } = useLiveStatus();
  const d = device.data;
  // Tor ekranda yorliqlar gorizontal suriladi — faol yorliq doim ko'rinib tursin (sahifa vertikal surilmaydi)
  const tabsRef = useRef<HTMLDivElement>(null);
  const ready = !!d;
  useEffect(() => {
    const bar = tabsRef.current;
    const el = bar?.querySelector<HTMLElement>('[aria-selected="true"]');
    if (bar && el) bar.scrollLeft = Math.max(0, el.offsetLeft - bar.offsetLeft - (bar.clientWidth - el.offsetWidth) / 2);
  }, [tab, ready]);
  usePageMeta({
    title: d?.hostname ?? "Kompyuter",
    crumbs: d
      ? [
          { label: d.region_name, to: `/districts${qs({ region: d.region_id })}` },
          { label: d.district_name, to: `/schools${qs({ district: d.district_id })}` },
          { label: d.school_name, to: `/devices${qs({ level: "school", id: d.school_id })}` },
        ]
      : [{ label: "Kompyuterlar", to: "/devices" }],
  });

  if (device.error) return <p className="error">{device.error}</p>;
  if (!d) return <p className="muted">Yuklanmoqda…</p>;
  const live = overrides.get(d.id);
  const status = live ?? d.status;
  const reason = live ? reasons.get(d.id) : d.status_reason;

  return (
    <DeviceIconsProvider deviceId={d.id}>
      <div className="devpage">
        <LocationHeader device={d} />
        <DeviceSummary device={d} status={status} reason={reason} components={hw.data?.components} />

        <div className="tabs" role="tablist" ref={tabsRef}>
          {tabs.map((t) => (
            <button key={t.key} role="tab" aria-selected={tab === t.key} className={tab === t.key ? "tab active" : "tab"} onClick={() => setTab(t.key)}>
              <Ic name={t.icon} size="s" /> {t.label}
              {t.key === "hardware" && !!hw.data?.alerts.filter((a) => !a.resolved_at).length && (
                <span className="tab__badge">{hw.data.alerts.filter((a) => !a.resolved_at).length}</span>
              )}
            </button>
          ))}
        </div>

        {tab === "day" && <DayTab deviceId={d.id} apps={allowed("devices.software")} />}
        {tab === "period" && <PeriodTab deviceId={d.id} apps={allowed("devices.software")} />}
        {tab === "hardware" && (
          <HardwareTab device={d} hw={hw.data} loading={hw.loading} error={hw.error} reload={hw.reload} canResolve={allowed("alerts.resolve")} />
        )}
        {tab === "peripherals" && <PeripheralsTab deviceId={d.id} />}
        {tab === "software" && <SoftwareTab deviceId={d.id} />}
        {tab === "manage" && <ManageTab device={d} onChanged={device.reload} />}
      </div>
    </DeviceIconsProvider>
  );
}

// ------------------------------------------------------------------ joylashuv sarlavhasi

/** Qaysi viloyat, tuman va maktabga tegishli — sahifaning eng tepasida, katta va bosiladigan. */
function LocationHeader({ device: d }: { device: Device }) {
  return (
    <section className="loc-head" aria-label="Kompyuter joylashuvi">
      <span className="loc-head__icon">
        <Ic name="school" />
      </span>
      <div className="loc-head__main">
        <ol className="loc-path">
          <li>
            <Link className="loc-step" to={`/districts${qs({ region: d.region_id })}`}>
              <small>Hudud (viloyat)</small>
              <span className="loc-step__v">{d.region_name}</span>
            </Link>
          </li>
          <li>
            <Link className="loc-step" to={`/schools${qs({ district: d.district_id })}`}>
              <small>Tuman / shahar</small>
              <span className="loc-step__v">{d.district_name}</span>
            </Link>
          </li>
          <li>
            <Link className="loc-step loc-step--school" to={`/schools${qs({ school: d.school_id })}`}>
              <small>Maktab</small>
              <span className="loc-step__v">{d.school_name}</span>
            </Link>
          </li>
        </ol>
      </div>
      <div className="loc-head__actions">
        <Link className="btn-ghost btn-sm" to={`/devices${qs({ level: "school", id: d.school_id })}`}>
          <Ic name="monitor" size="xs" /> Maktabning barcha kompyuterlari
        </Link>
        <Link className="btn-ghost btn-sm" to={`/schools${qs({ school: d.school_id })}`}>
          <Ic name="pin" size="xs" /> Xaritada
        </Link>
      </div>
    </section>
  );
}

// ------------------------------------------------------------------ kompyuter: sarlavha, identifikatorlar, qisqa uskuna

const STATUS_TONE = { online: "tone-success", no_connection: "tone-warning", offline: "tone-neutral" } as const;

const normMac = (s: string | null | undefined) => (s ?? "").toUpperCase().replace(/-/g, ":").trim();

function DeviceSummary({
  device: d,
  status,
  reason,
  components,
}: {
  device: Device;
  status: Device["status"];
  reason?: string;
  components?: Component[];
}) {
  const installed = (components ?? []).filter((c) => !c.removed_at);
  const activeNic = d.mac ? installed.find((c) => c.kind === "nic" && normMac(c.serial) === normMac(d.mac)) : undefined;
  const oldAgent = !d.machine_uuid && !d.local_ip && !d.mac;
  const noData = oldAgent ? "Aniqlanmagan — agent yangilangach ko'rinadi" : "Aniqlanmagan";

  return (
    <section className="card stack" style={{ gap: "1.25rem" }}>
      <div className="dev-head">
        <span className={`dev-head__avatar ${STATUS_TONE[status]}`}>
          <Ic name="monitor" />
        </span>
        <div className="dev-head__main">
          <div className="dev-head__name">
            <h2>{d.hostname}</h2>
            <StatusBadge status={status} reason={reason} />
            <ConditionBadge condition={d.condition} />
          </div>
          <div className="dev-head__meta">
            <span>
              <Ic name="monitor" size="xs" /> {d.os_version || OS_LABEL[d.os]}
            </span>
            <span>
              <Ic name="shield" size="xs" /> Agent {d.agent_version ?? "—"}
            </span>
            <span>
              <Ic name="clock" size="xs" /> Oxirgi aloqa: {fmtAgo(d.last_seen_at)}
            </span>
            <span>
              <Ic name="calendar" size="xs" /> Ro'yxatga olingan: {fmtDate(d.enrolled_at)}
            </span>
          </div>
        </div>
      </div>

      <div>
        <div className="row-between" style={{ marginBottom: "0.625rem" }}>
          <h3 style={{ fontSize: "1rem" }}>Tarmoq va identifikatorlar</h3>
          {d.net_seen_at && <span className="muted small">Yangilangan: {fmtAgo(d.net_seen_at)}</span>}
        </div>
        <div className="idgrid">
          <IdCell
            icon="globe"
            tone="tone-primary"
            label="Public IP (tashqi)"
            value={d.public_ip}
            empty="Agent serverga qayta ulanganda aniqlanadi"
            note="Maktab internetining tashqi manzili"
          />
          <IdCell
            icon="lan"
            tone="tone-success"
            label="Private IP (ichki)"
            value={d.local_ip}
            empty={noData}
            note={d.net_iface ? `${d.net_iface} kartasi orqali` : "Lokal tarmoqdagi manzil"}
          />
          <IdCell
            icon="ethernet"
            tone="tone-warning"
            label="Faol MAC manzil"
            value={d.mac}
            empty={noData}
            note={activeNic ? cleanModel(activeNic.model) : d.net_iface ? `${d.net_iface} kartasi` : "Serverga chiqadigan tarmoq kartasi"}
          />
          <IdCell icon="fingerprint" tone="tone-neutral" label="Machine UUID" wrap value={d.machine_uuid} empty={noData} note="SMBIOS tizim identifikatori" />
        </div>
      </div>

      <SpecLine device={d} components={installed} loading={!components} />
    </section>
  );
}

function IdCell({
  icon,
  tone,
  label,
  value,
  empty,
  note,
  wrap,
}: {
  icon: IconName;
  tone: string;
  label: string;
  value: string | null;
  empty: string;
  note?: string;
  /** Uzun qiymat (UUID) — chiziqcha joyidan keyingi qatorga o'tadi; IP va MAC bir qatorda */
  wrap?: boolean;
}) {
  return (
    <div className="idcell">
      <span className={`idcell__icon ${tone}`}>
        <Ic name={icon} size="s" />
      </span>
      <div className="idcell__body">
        <span className="idcell__k">{label}</span>
        <span className={`idcell__v${value ? "" : " is-empty"}${wrap || !value ? " idcell__v--wrap" : ""}`} title={value ?? undefined}>
          {value || empty}
        </span>
        {value && note && <span className="idcell__s">{note}</span>}
      </div>
      {value && <CopyButton text={value} label={label} />}
    </div>
  );
}

function CopyButton({ text, label }: { text: string; label: string }) {
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!done) return;
    const t = setTimeout(() => setDone(false), 1500);
    return () => clearTimeout(t);
  }, [done]);
  return (
    <button
      className={done ? "copy-btn is-done" : "copy-btn"}
      title={done ? "Nusxalandi" : "Nusxa olish"}
      aria-label={`${label}: nusxa olish`}
      onClick={() => navigator.clipboard?.writeText(text).then(() => setDone(true))}
    >
      <Ic name={done ? "check" : "copy"} size="s" />
    </button>
  );
}

/** Uskuna turlari: nomi, ikonka va belgi rangi (hamma joyda bir xil). */
const KIND_META: Record<string, { icon: IconName; color: string }> = {
  cpu: { icon: "cpu", color: "var(--series-1)" },
  motherboard: { icon: "board", color: "var(--series-7)" },
  ram: { icon: "ram", color: "var(--series-3)" },
  disk: { icon: "disk", color: "var(--series-4)" },
  gpu: { icon: "gpu", color: "var(--series-2)" },
  nic: { icon: "ethernet", color: "var(--series-6)" },
  camera: { icon: "camera", color: "var(--series-5)" },
};
const KIND_ORDER = ["cpu", "motherboard", "ram", "disk", "gpu", "nic", "camera"];
const kindRank = (k: string) => (KIND_ORDER.includes(k) ? KIND_ORDER.indexOf(k) : KIND_ORDER.length);
const kindLabel = (k: string) => (k === "camera" ? "Veb-kamera" : (COMPONENT_LABEL[k] ?? k));

function KindIcon({ kind, small }: { kind: string; small?: boolean }) {
  const m = KIND_META[kind] ?? {
    icon: "package" as IconName,
    color: "var(--series-other)",
  };
  return (
    <span className={small ? "kind-ico kind-ico--s" : "kind-ico"} style={{ "--kind": m.color } as CSSProperties} aria-hidden="true">
      <Ic name={m.icon} size="s" />
    </span>
  );
}

/** Uskuna ishlab chiqaruvchisi: disk — model kodidan, qolganlari — vendor va model nomidan. */
function componentBrand(c: Component | undefined) {
  if (!c) return null;
  if (c.kind === "disk") return vendorBrand(diskVendor(c.model, c.vendor));
  if (c.kind === "camera") return null;
  return vendorBrand(c.vendor, c.model);
}

/** Brend aniqlansa — uning belgisi (Intel, AMD, NVIDIA, Apple ...), aks holda tur ikonkasi. */
function HwIcon({ c, kind, small }: { c?: Component; kind: string; small?: boolean }) {
  const brand = componentBrand(c);
  return brand ? <BrandIcon brand={brand} size={small ? "s" : "m"} /> : <KindIcon kind={kind} small={small} />;
}

/** "Samsung · NVMe SSD · 512 GB" */
function diskLine(c: Component): string {
  return [diskVendor(c.model, c.vendor) ?? "Ishlab chiqaruvchi noma'lum", DISK_TYPE_LABEL[c.type] ?? "turi noma'lum", fmtBytes(c.capacity_bytes)].join(" · ");
}

function SpecLine({ device: d, components, loading }: { device: Device; components: Component[]; loading: boolean }) {
  const of = (k: string) => components.filter((c) => c.kind === k);
  const cpu = of("cpu")[0];
  const rams = of("ram");
  const ramBytes = rams.reduce((s, c) => s + (c.capacity_bytes ?? 0), 0);
  const ramType = rams.find((c) => c.type)?.type;
  const disks = of("disk").sort((a, b) => (b.capacity_bytes ?? 0) - (a.capacity_bytes ?? 0));
  const gpus = of("gpu").filter((g) => !/basic display|remote display|virtual/i.test(g.model));
  const board = of("motherboard")[0];

  const items: { kind: string; label: string; value: ReactNode; sub?: ReactNode; c?: Component }[] = [
    { kind: "cpu", label: "Protsessor", value: cpu ? cleanModel(cpu.model) : "—", sub: cpu?.vendor, c: cpu },
    {
      kind: "ram",
      label: "Operativ xotira",
      value: ramBytes ? `${fmtBytes(ramBytes)}${ramType ? ` ${ramType}` : ""}` : "—",
      sub: rams.length ? `${rams.length} ta modul` : undefined,
    },
    {
      kind: "disk",
      label: disks.length > 1 ? `Disklar (${disks.length})` : "Disk",
      value: disks.length
        ? `${diskVendor(disks[0].model, disks[0].vendor) ?? "Noma'lum"} · ${DISK_TYPE_LABEL[disks[0].type] ?? "turi noma'lum"} · ${fmtBytes(disks[0].capacity_bytes)}`
        : "—",
      sub: disks.length > 1 ? disks.slice(1).map(diskLine).join("; ") : disks[0]?.model,
      c: disks[0],
    },
    { kind: "gpu", label: "Videokarta", value: gpus.length ? gpus.map((g) => cleanModel(g.model)).join(", ") : "—", sub: gpus[0]?.vendor, c: gpus[0] },
    {
      kind: "motherboard",
      label: "Ona plata",
      value: board ? `${board.vendor} ${board.model}`.trim() : "—",
      sub: board?.serial ? `S/N ${board.serial}` : undefined,
      c: board,
    },
  ];
  if (loading) return <p className="muted small">Uskunalar yuklanmoqda…</p>;
  if (!components.length) return <p className="muted small">Uskunalar ro'yxati hali kelmagan ({d.hostname} agenti inventar yubormagan).</p>;
  return (
    <div className="specline">
      {items.map((it) => (
        <div key={it.kind} className="spec" title={typeof it.value === "string" ? it.value : undefined}>
          <HwIcon c={it.c} kind={it.kind} small />
          <div className="spec__body">
            <small>{it.label}</small>
            <span className="spec__v">{it.value}</span>
            {it.sub && <span className="spec__s">{it.sub}</span>}
          </div>
        </div>
      ))}
    </div>
  );
}

// ------------------------------------------------------------------ Kun xronologiyasi

const DAY_RE = /^\d{4}-\d{2}-\d{2}$/;
const dayFromIso = (s: string) => new Date(`${s}T00:00:00+05:00`);

/** apps — dasturlar ishlatilishini ko'rish ruxsati (devices.software); bo'lmasa faqat yoqilgan/o'chirilgan vaqtlar. */
function DayTab({ deviceId, apps: showApps }: { deviceId: string; apps: boolean }) {
  const [params, setParams] = useSearchParams();
  const todayIso = isoDay(new Date());
  const raw = params.get("day");
  const day = raw && DAY_RE.test(raw) && raw <= todayIso ? raw : todayIso;
  const isToday = day === todayIso;
  const setDay = (v: string) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        if (!v || v >= todayIso) n.delete("day");
        else n.set("day", v);
        return n;
      },
      { replace: true },
    );
  const [full, setFull] = useState(false);

  const dayStart = dayFromIso(day);
  const dayEnd = addDays(dayStart, 1);
  const range = qs({ from: dayStart.toISOString(), to: dayEnd.toISOString() });
  const refresh = isToday ? { refreshMs: 60_000 } : {};
  const tl = useApi<TimelineData>(`/api/devices/${deviceId}/timeline${range}`, refresh);
  const ss = useApi<AppSession[]>(showApps ? `/api/devices/${deviceId}/usage/sessions${range}` : null, refresh);

  const segments = tl.data?.segments ?? [];
  const sessions = ss.data ?? [];
  const power = tl.data?.power_events ?? [];
  const totals = tl.data?.totals;
  const now = new Date();
  const view = dayWindow(segments, dayStart, full);

  const on = segments.filter(isOnSegment);
  const last = on[on.length - 1];
  // Bugungi oxirgi bo'lak "hozir"gacha boradi: u yoniq bo'lsa — kompyuter hozir ishlayapti
  const tail = segments[segments.length - 1];
  const runningNow = isToday && !!tail && isOnSegment(tail) && now.getTime() - new Date(tail.end).getTime() < 3 * 60_000;
  // Kompyuter yarim tundan oldin yoqilgan va o'chirilmagan — "00:00 da yoqildi" emas
  const fromYesterday = !!on[0] && new Date(on[0].start).getTime() <= dayStart.getTime();
  const powerOns = power.filter((p) => p.kind === "boot" || p.kind === "wake").length;
  const unclean = power.filter((p) => p.kind === "unclean_shutdown").length;
  const activeSec = sessions.reduce((s, x) => s + x.duration_sec, 0);
  const apps = useMemo(() => {
    const by = new Map<string, number>();
    for (const s of sessions) by.set(s.app_name, (by.get(s.app_name) ?? 0) + s.duration_sec);
    return [...by.entries()].sort((a, b) => b[1] - a[1]).map(([app_name, seconds]) => ({ app_name, seconds }));
  }, [sessions]);

  const shift = (n: number) => setDay(isoDay(addDays(dayStart, n)));
  const loading = tl.loading || (showApps && ss.loading);

  return (
    <>
      <div className="filters">
        <div className="dayctl">
          <button className="icon-btn" aria-label="Oldingi kun" onClick={() => shift(-1)}>
            <Ic name="chevronLeft" size="s" />
          </button>
          <input type="date" value={day} max={todayIso} onChange={(e) => DAY_RE.test(e.target.value) && setDay(e.target.value)} aria-label="Kun" />
          <button className="icon-btn" aria-label="Keyingi kun" onClick={() => shift(1)} disabled={isToday}>
            <Ic name="chevron" size="s" />
          </button>
          {!isToday && (
            <button className="btn-ghost btn-sm" onClick={() => setDay(todayIso)}>
              Bugun
            </button>
          )}
        </div>
        <div className="segmented segmented--s" role="group" aria-label="Ko'rinish">
          <button aria-pressed={!full} onClick={() => setFull(false)}>
            Faol soatlar
          </button>
          <button aria-pressed={full} onClick={() => setFull(true)}>
            Butun kun (00–24)
          </button>
        </div>
      </div>

      <div className={loading ? "tiles is-loading" : "tiles"}>
        <StatTile
          label={fromYesterday ? "Kun boshida" : "Birinchi yoqilish"}
          icon={<Ic name="power" size="s" />}
          value={fromYesterday ? "Yoniq edi" : on[0] ? fmtTime(on[0].start) : "—"}
          note={fromYesterday ? "oldingi kundan beri yoniq" : on[0] ? undefined : "bu kunda yoqilmagan"}
        />
        <StatTile
          label={runningNow ? "Hozirgi holat" : tail?.state === "unknown" ? "Oxirgi aloqa" : "Oxirgi o'chish"}
          icon={<Ic name={runningNow ? "activity" : "moon"} size="s" />}
          value={runningNow ? "Yoniq" : last ? fmtTime(last.end) : "—"}
          note={runningNow ? `${fmtTime(last.start)} dan beri` : tail?.state === "unknown" ? "yoniq yoki o'chiqligi noma'lum" : undefined}
        />
        <StatTile
          label="Jami yoniq"
          icon={<Icon name="check" color={SEGMENT_META.on.color} />}
          value={totals ? fmtDuration(totals.on + totals.on_no_connection) : "—"}
          note={totals?.on_no_connection ? `shundan ${fmtDuration(totals.on_no_connection)} aloqasiz` : totals?.unknown ? undefined : "aloqa uzilmagan"}
        />
        {showApps && <StatTile label="Faol ishlatildi" icon={<Ic name="apps" size="s" />} value={fmtDuration(activeSec)} note="dastur oynasi oldingi planda" />}
        <StatTile
          label="Yoqilishlar"
          icon={<Ic name="refresh" size="s" />}
          value={powerOns}
          note={unclean ? <span style={{ color: "var(--error)" }}>{unclean} marta kutilmaganda o'chgan</span> : "yuklanish va uyg'onish"}
        />
      </div>

      <Card
        title={`Kun davomida — ${isToday ? "bugun" : fmtDate(dayStart.toISOString())}`}
        subtitle={full ? "00:00 dan 24:00 gacha (Toshkent vaqti)" : "Kompyuter ishlagan soatlar atrofi — butun kunni ko'rish uchun yuqoridagi tugmani bosing"}
        loading={loading}
        error={tl.error ?? ss.error}
        table={<TimelineTable segments={segments} />}
      >
        <div className="stack" style={{ gap: "0.875rem" }}>
          <div className="row row--wrap" style={{ gap: "0.5rem 1.25rem", justifyContent: "space-between" }}>
            <Legend items={Object.values(SEGMENT_META)} />
            <ul className="legend">
              {(["boot", "shutdown", "sleep", "wake", "unclean_shutdown"] as const).map((k) => (
                <li key={k}>
                  <span
                    className="daytl__mark"
                    style={{
                      position: "static",
                      transform: "none",
                      width: 18,
                      height: 18,
                      background: POWER_META[k].color,
                    }}
                  >
                    <Ic name={POWER_META[k].icon} size="xs" />
                  </span>
                  {POWER_META[k].label.replace(/ \(.*\)$/, "")}
                </li>
              ))}
            </ul>
          </div>
          <DayTimeline segments={segments} sessions={sessions} power={power} dayStart={dayStart} view={view} now={isToday ? now : undefined} />
        </div>
      </Card>

      <div className="grid-2">
        <Card title="Kun jurnali" subtitle="Kompyuter kun bo'yi qanday ishlagani — vaqt tartibida" loading={loading}>
          <DayJournal segments={segments} sessions={sessions} power={power} status={tl.data?.status_events ?? []} dayStart={dayStart} now={isToday ? now : undefined} />
        </Card>
        {showApps && (
          <Card
            title="Dasturlar bo'yicha vaqt"
            subtitle="Shu kuni oynasi oldingi planda bo'lgan vaqt"
            loading={ss.loading}
            error={ss.error}
            empty={!apps.length}
          >
            <AppTimeList items={apps} />
          </Card>
        )}
      </div>
    </>
  );
}

function AppTimeList({ items }: { items: { app_name: string; seconds: number }[] }) {
  const max = Math.max(1, ...items.map((i) => i.seconds));
  return (
    <ul className="applist">
      {items.slice(0, 15).map((a) => (
        <li key={a.app_name} title={a.app_name}>
          <AppIcon name={a.app_name} />
          <span className="applist__name">{appLabel(a.app_name)}</span>
          <span className="applist__val">{fmtDuration(a.seconds)}</span>
          <span className="progress">
            <span
              style={{
                width: `${(a.seconds / max) * 100}%`,
                background: appMeta(a.app_name).color,
              }}
            />
          </span>
        </li>
      ))}
    </ul>
  );
}

// ------------------------------------------------------------------ Davr statistikasi

const MAX_TIMELINE_DAYS = 31;

/** Oraliqqa qarab ustun o'lchami: 2 kungacha — soat, 3 oygacha — kun, undan ko'p — oy. */
function bucketFor(r: DateRange): "hour" | "day" | "month" {
  const days = rangeDays(r);
  return days <= 2 ? "hour" : days <= 92 ? "day" : "month";
}

function PeriodTab({ deviceId, apps: showApps }: { deviceId: string; apps: boolean }) {
  const [range, setRange] = useRange("7d");
  // Timeline batafsil (daqiqa aniqligi) — ko'pi bilan oxirgi 31 kun
  const tlFrom = new Date(Math.max(range.from.getTime(), addDays(range.to, -MAX_TIMELINE_DAYS).getTime()));
  const timeline = useApi<TimelineData>(`/api/devices/${deviceId}/timeline${qs({ from: tlFrom.toISOString(), to: range.to.toISOString() })}`);

  const bucket = bucketFor(range);
  const uptime = useApi<UptimeBucket[]>(`/api/devices/${deviceId}/uptime${qs({ ...rangeQuery(range), bucket })}`);
  const usage = useApi<AppUsage[]>(showApps ? `/api/devices/${deviceId}/usage${qs({ ...rangeQuery(range), limit: 20 })}` : null);

  const totals = timeline.data?.totals;
  const xLabel = (iso: string) => (bucket === "hour" ? fmtTime(iso) : bucket === "day" ? fmtDayShort(iso) : fmtMonth(iso));
  const xTitle = (iso: string) => (bucket === "hour" ? fmtDateTime(iso) : bucket === "day" ? fmtDate(iso) : fmtMonth(iso));

  return (
    <>
      <div className="filters">
        <RangePicker value={range.key} onChange={setRange} />
      </div>

      {totals && (
        <div className={timeline.loading ? "tiles is-loading" : "tiles"}>
          {(["on", "on_no_connection", "off", ...(totals.unknown ? (["unknown"] as const) : [])] as const).map((s) => (
            <StatTile
              key={s}
              label={SEGMENT_META[s].label}
              icon={<Icon name={SEGMENT_META[s].icon} color={SEGMENT_META[s].color} />}
              value={fmtDuration(totals[s])}
            />
          ))}
          <StatTile
            label="Yoqilishlar soni"
            value={timeline.data?.power_events.filter((e) => e.kind === "boot" || e.kind === "wake").length ?? 0}
            note="yuklanish va uyqudan uyg'onish"
          />
        </div>
      )}

      <Card
        title="Yoqilgan / o'chirilgan vaqtlar"
        subtitle={tlFrom > range.from ? `Batafsil ko'rinish — oxirgi ${MAX_TIMELINE_DAYS} kun` : "Har bir qator — bitta kun (Toshkent vaqti)"}
        loading={timeline.loading}
        error={timeline.error}
        empty={!timeline.data?.segments.length}
        table={<TimelineTable segments={timeline.data?.segments ?? []} />}
      >
        <Timeline segments={timeline.data?.segments ?? []} from={tlFrom} to={range.to} />
      </Card>

      <div className="grid-2">
        <Card
          title={`Ish vaqti — ${bucket === "hour" ? "soatlar" : bucket === "day" ? "kunlar" : "oylar"} bo'yicha`}
          subtitle="Kompyuter yoqilgan bo'lgan vaqt"
          loading={uptime.loading}
          error={uptime.error}
          empty={!uptime.data?.length}
          table={
            <table className="table">
              <tbody>
                {uptime.data?.map((u) => (
                  <tr key={u.bucket}>
                    <td>{xTitle(u.bucket)}</td>
                    <td className="num">{fmtDuration(u.seconds)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          }
        >
          <ColumnChart
            unit={bucket === "hour" ? "daq" : "soat"}
            data={(uptime.data ?? []).map((u) => ({
              key: u.bucket,
              label: xLabel(u.bucket),
              title: xTitle(u.bucket),
              // Soatlik ustunda maksimum 60 daqiqa — daqiqada ko'rsatamiz, qolganida soatda
              value: bucket === "hour" ? Math.round(u.seconds / 60) : toHours(u.seconds),
            }))}
            format={(v) => `${fmtNumber(v)} ${bucket === "hour" ? "daq" : "soat"}`}
          />
        </Card>

        {showApps && (
          <Card
            title="Dasturlar ishlatilishi"
            subtitle="Oynasi faol (oldingi planda) bo'lgan vaqt; 5 daqiqadan ortiq harakatsizlik hisoblanmaydi"
            loading={usage.loading}
            error={usage.error}
            empty={!usage.data?.length}
          >
            <AppTimeList items={usage.data ?? []} />
          </Card>
        )}
      </div>
    </>
  );
}

// ------------------------------------------------------------------ Uskunalar

function HardwareTab({
  device,
  hw,
  loading,
  error,
  reload,
  canResolve,
}: {
  device: Device;
  hw?: HardwareData;
  loading: boolean;
  error: string | null;
  reload: () => void;
  canResolve: boolean;
}) {
  const [busy, setBusy] = useState<number | null>(null);
  const installed = (hw?.components ?? []).filter((c) => !c.removed_at);
  const removed = (hw?.components ?? []).filter((c) => c.removed_at);
  const sorted = [...installed].sort((a, b) => kindRank(a.kind) - kindRank(b.kind) || a.slot.localeCompare(b.slot));
  const openAlerts = (hw?.alerts ?? []).filter((a) => !a.resolved_at).length;

  const resolve = async (alertId: number) => {
    setBusy(alertId);
    try {
      await api(`/api/devices/${device.id}/alerts/${alertId}/resolve`, { method: "POST" });
      reload();
    } finally {
      setBusy(null);
    }
  };

  return (
    <>
      <Card
        title={`O'rnatilgan qismlar (${installed.length})`}
        subtitle="Agent oxirgi yuborgan inventar; disk ishlab chiqaruvchisi model kodidan aniqlanadi"
        loading={loading}
        error={error}
        empty={!installed.length}
      >
        <div className="hw-grid">
          {sorted.map((c, i) => (
            <HwCard key={`${c.kind}-${c.serial}-${c.slot}-${i}`} c={c} activeMac={device.mac} />
          ))}
        </div>
      </Card>

      {hw && !hw.alerts.length && (
        <p className="notice row" style={{ gap: "0.5rem" }}>
          <Icon name="check" color="var(--status-good)" /> Uskuna ogohlantirishlari yo'q — ro'yxatga olingandan beri hech bir qism almashtirilmagan yoki olib
          qo'yilmagan.
        </p>
      )}
      {!!hw?.alerts.length && (
        <Card
          title={`Ogohlantirishlar${openAlerts ? ` — ${openAlerts} ta ochiq` : ""}`}
          subtitle="Qism almashtirildi, olib qo'yildi yoki qo'shildi"
          loading={loading}
        >
          <div className="table-wrap">
            <table className="table">
              <tbody>
                {hw?.alerts.map((a) => (
                  <tr key={a.id}>
                    <td className="muted">{fmtDateTime(a.occurred_at)}</td>
                    <td>
                      {!a.resolved_at && <Icon name="alert" color="var(--status-serious)" />} {ALERT_LABEL[a.kind] ?? a.kind}
                    </td>
                    <td className="mono small">{describeAlert(a.details)}</td>
                    <td>
                      {a.resolved_at ? (
                        <span className="muted">Ko'rib chiqilgan</span>
                      ) : !canResolve ? (
                        <span className="muted">Ochiq</span>
                      ) : (
                        <button className="btn-ghost" disabled={busy === a.id} onClick={() => resolve(a.id)}>
                          Ko'rib chiqildi
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      {removed.length > 0 && (
        <Card title={`Olib tashlangan qismlar (${removed.length})`} subtitle="Tarix uchun saqlanadi">
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Turi</th>
                  <th>Model</th>
                  <th>Seriya raqami</th>
                  <th className="num">Hajmi</th>
                  <th>Birinchi ko'rilgan</th>
                  <th>Olib tashlangan</th>
                </tr>
              </thead>
              <tbody>
                {removed.map((c, i) => (
                  <tr key={i}>
                    <td>
                      <span className="app-cell">
                        <HwIcon c={c} kind={c.kind} small />
                        {kindLabel(c.kind)}
                      </span>
                    </td>
                    <td>{cleanModel(c.model) || "—"}</td>
                    <td className="mono">{c.serial || "—"}</td>
                    <td className="num">{fmtBytes(c.capacity_bytes)}</td>
                    <td className="muted">{fmtDate(c.first_seen_at)}</td>
                    <td>{fmtDate(c.removed_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}
    </>
  );
}

function HwCard({ c, activeMac }: { c: Component; activeMac: string | null }) {
  const isActiveNic = c.kind === "nic" && !!activeMac && normMac(c.serial) === normMac(activeMac);
  const tags: { text: string; cls?: string }[] = [];
  let vendor = c.vendor;
  if (c.kind === "disk") {
    vendor = diskVendor(c.model, c.vendor) ?? "";
    tags.push({ text: vendor || "Ishlab chiqaruvchi noma'lum", cls: vendor ? "chip--info" : undefined });
    tags.push({ text: DISK_TYPE_LABEL[c.type] ?? "Turi noma'lum", cls: c.type === "HDD" ? "chip--warning" : c.type ? "chip--success" : undefined });
  } else {
    if (vendor) tags.push({ text: vendor, cls: "chip--info" });
    if (c.type) tags.push({ text: c.type });
  }
  if (c.capacity_bytes) tags.push({ text: fmtBytes(c.capacity_bytes) });
  if (isActiveNic) tags.push({ text: "Faol — serverga ulangan", cls: "chip--success" });

  const meta: [string, string][] = [];
  if (c.serial) meta.push([c.kind === "nic" ? "MAC" : "S/N", c.serial]);
  if (c.slot && c.kind !== "gpu" && c.kind !== "camera") meta.push(["Joyi", c.slot]);
  meta.push(["Birinchi ko'rilgan", fmtDate(c.first_seen_at)]);

  return (
    <div className={isActiveNic ? "hw-card is-active" : "hw-card"}>
      <HwIcon c={c} kind={c.kind} />
      <div className="hw-card__body">
        <span className="hw-card__kind">
          <Ic name={(KIND_META[c.kind] ?? { icon: "package" }).icon} size="xs" /> {kindLabel(c.kind)}
        </span>
        <span className="hw-card__model">{cleanModel(c.model) || "Model noma'lum"}</span>
        <div className="hw-card__tags">
          {tags.map((t) => (
            <span key={t.text} className={`chip ${t.cls ?? "chip--plain"}`}>
              {t.text}
            </span>
          ))}
        </div>
        <dl className="hw-card__meta">
          {meta.map(([k, v]) => (
            <FragmentKV key={k} k={k} v={v} />
          ))}
        </dl>
      </div>
    </div>
  );
}

function FragmentKV({ k, v }: { k: string; v: string }) {
  return (
    <>
      <dt>{k}</dt>
      <dd>{v}</dd>
    </>
  );
}

function describeAlert(details: Record<string, unknown>): string {
  const pick = (o: unknown) =>
    o && typeof o === "object" ? [(o as Record<string, string>).model, (o as Record<string, string>).serial].filter(Boolean).join(" · ") : "";
  if (details.old || details.new) return `${pick(details.old)} → ${pick(details.new)}`;
  if (details.component) return pick(details.component);
  return Object.entries(details)
    .map(([k, v]) => `${k}: ${typeof v === "object" ? JSON.stringify(v) : String(v)}`)
    .join(", ");
}

// ------------------------------------------------------------------ Tashqi qurilmalar

const PERIPH_META: Record<PeripheralKind, { label: string; plural: string; icon: IconName; color: string }> = {
  keyboard: { label: "Klaviatura", plural: "Klaviaturalar", icon: "keyboard", color: "var(--series-1)" },
  mouse: { label: "Sichqoncha", plural: "Sichqonchalar", icon: "mouse", color: "var(--series-7)" },
  storage: { label: "USB xotira", plural: "Fleshka va tashqi disklar", icon: "flash", color: "var(--series-2)" },
  phone: { label: "Telefon / planshet", plural: "Telefon va planshetlar", icon: "phone", color: "var(--series-8)" },
  camera: { label: "Veb-kamera", plural: "Veb-kameralar", icon: "camera", color: "var(--series-5)" },
  monitor: { label: "Monitor", plural: "Monitorlar", icon: "monitor", color: "var(--series-3)" },
  printer: { label: "Printer", plural: "Printerlar", icon: "printer", color: "var(--series-6)" },
  audio: { label: "Audio qurilma", plural: "Quloqchin, karnay va mikrofonlar", icon: "headphones", color: "var(--series-4)" },
  gamepad: { label: "O'yin pulti", plural: "O'yin pultlari", icon: "gamepad", color: "var(--series-8)" },
  scanner: { label: "Skaner", plural: "Skanerlar", icon: "scanner", color: "var(--series-6)" },
  reader: { label: "Karta o'quvchi", plural: "Karta o'quvchilar", icon: "card", color: "var(--series-other)" },
  biometric: { label: "Barmoq izi skaneri", plural: "Biometrik qurilmalar", icon: "fingerprint", color: "var(--series-other)" },
  network: { label: "Tarmoq adapteri", plural: "Tarmoq adapterlari", icon: "wifi", color: "var(--series-1)" },
  other: { label: "Boshqa qurilma", plural: "Boshqa qurilmalar", icon: "plug", color: "var(--series-other)" },
};
const PERIPH_ORDER = Object.keys(PERIPH_META) as PeripheralKind[];
const periphMeta = (k: string) => PERIPH_META[k as PeripheralKind] ?? PERIPH_META.other;

const BUS_LABEL: Record<PeripheralBus, string> = {
  usb: "USB",
  bluetooth: "Bluetooth",
  internal: "Ichki",
  network: "Tarmoq",
  display: "Video kabel",
  other: "Boshqa ulanish",
};

function PeriphIcon({ p, small }: { p: Pick<Peripheral, "kind"> & Partial<Pick<Peripheral, "vendor" | "name">>; small?: boolean }) {
  const m = periphMeta(p.kind);
  return (
    <span className={small ? "kind-ico kind-ico--s" : "kind-ico"} style={{ "--kind": m.color } as CSSProperties} title={m.label} aria-hidden="true">
      <Ic name={m.icon} size="s" />
    </span>
  );
}

function PeripheralsTab({ deviceId }: { deviceId: string }) {
  const res = useApi<PeripheralsData>(`/api/devices/${deviceId}/peripherals`, { refreshMs: 60_000 });
  const [showAll, setShowAll] = useState(false);
  const data = res.data;
  const items = data?.items ?? [];
  const now = items.filter((p) => p.connected);
  const past = items.filter((p) => !p.connected).sort((a, b) => (b.last_disconnected_at ?? "").localeCompare(a.last_disconnected_at ?? ""));
  const sortedNow = [...now].sort((a, b) => PERIPH_ORDER.indexOf(a.kind) - PERIPH_ORDER.indexOf(b.kind) || a.name.localeCompare(b.name));
  const count = (...k: PeripheralKind[]) => now.filter((p) => k.includes(p.kind)).length;
  const storageEver = items.filter((p) => p.kind === "storage");
  const events = data?.events ?? [];

  if (data && !data.supported) {
    return (
      <div className="empty-state card">
        <span className="empty-state__icon">
          <Ic name="usb" />
        </span>
        <h3>Tashqi qurilmalar hali ma'lum emas</h3>
        <p className="muted">
          Bu kompyuterdagi agent eski versiyada — u klaviatura, sichqoncha, fleshka, veb-kamera va monitorlar ro'yxatini yubormaydi. Agent avtomatik
          yangilangach (1.2.0 va undan yangi) ro'yxat shu yerda bir daqiqa ichida paydo bo'ladi.
        </p>
      </div>
    );
  }

  return (
    <>
      <div className={res.loading ? "tiles is-loading" : "tiles"}>
        <StatTile
          label="Hozir ulangan"
          icon={<Ic name="plug" size="s" />}
          value={now.length}
          note={data?.updated_at ? `tekshirilgan: ${fmtAgo(data.updated_at)}` : undefined}
        />
        <StatTile
          label="Klaviatura va sichqoncha"
          icon={<Ic name="keyboard" size="s" />}
          value={`${count("keyboard")} / ${count("mouse")}`}
          note="klaviatura / sichqoncha"
        />
        <StatTile
          label="USB xotira"
          icon={<Ic name="flash" size="s" />}
          value={count("storage")}
          note={storageEver.length ? `jami ${storageEver.length} ta turli fleshka ulangan` : "fleshka ulanmagan"}
        />
        <StatTile
          label="Monitor"
          icon={<Ic name="monitor" size="s" />}
          value={count("monitor")}
          note={count("camera") ? `${count("camera")} ta veb-kamera` : "veb-kamera yo'q"}
        />
      </div>

      <Card
        title={`Hozir ulangan qurilmalar (${now.length})`}
        subtitle="Agent har daqiqada tekshiradi; simsiz qurilmalar qabul qiluvchisi (dongle) bo'yicha ko'rinadi"
        loading={res.loading}
        error={res.error}
        empty={!now.length}
        emptyText="Hozir hech qanday tashqi qurilma ulanmagan"
      >
        <div className="hw-grid">
          {sortedNow.map((p) => (
            <PeriphCard key={p.key} p={p} />
          ))}
        </div>
      </Card>

      <div className="grid-2">
        <Card
          title={`Avval ulangan (${past.length})`}
          subtitle="Hozir ulanmagan, lekin shu kompyuterda ko'rilgan qurilmalar"
          loading={res.loading}
          empty={!past.length}
          emptyText="Boshqa qurilma ko'rilmagan — barcha ko'rilgan qurilmalar hozir ulangan"
        >
          <ul className="plist">
            {(showAll ? past : past.slice(0, 12)).map((p) => (
              <li key={p.key}>
                <PeriphIcon p={p} small />
                <div className="plist__body">
                  <span className="plist__name">{p.name}</span>
                  <span className="plist__sub">
                    {[periphMeta(p.kind).label, p.vendor, p.capacity_bytes ? fmtBytes(p.capacity_bytes) : ""].filter(Boolean).join(" · ")}
                  </span>
                </div>
                <div className="plist__meta">
                  <span>{p.last_disconnected_at ? fmtAgo(p.last_disconnected_at) : "—"}</span>
                  <small>{p.connect_count > 1 ? `${p.connect_count} marta ulangan` : "bir marta"}</small>
                </div>
              </li>
            ))}
          </ul>
          {past.length > 12 && (
            <button className="text-btn" onClick={() => setShowAll(!showAll)}>
              {showAll ? "Qisqartirish" : `Yana ${past.length - 12} ta`}
            </button>
          )}
        </Card>

        <Card
          title="Ulanish tarixi"
          subtitle="Qurilma qachon ulandi va qachon uzildi (oxirgi 100 ta)"
          loading={res.loading}
          empty={!events.length}
          emptyText="Hali ulanish yoki uzilish bo'lmagan — fleshka ulansa shu yerda ko'rinadi"
        >
          <ol className="journal journal--compact">
            {events.slice(0, 100).map((e, i) => {
              const on = e.action === "connected";
              return (
                <li key={`${e.time}-${e.key}-${i}`}>
                  <span className="journal__t" title={fmtDateTime(e.time)}>
                    {fmtTime(e.time)}
                  </span>
                  <span className="journal__rail">
                    <span
                      className="journal__dot"
                      style={{
                        background: on ? "var(--status-good)" : "var(--state-off)",
                      }}
                    >
                      <Ic name={periphMeta(e.kind).icon} size="xs" />
                    </span>
                  </span>
                  <div className="journal__body">
                    <span className="journal__title">{e.name}</span>
                    <div className="sub">
                      {on ? "Ulandi" : "Uzildi"} · {periphMeta(e.kind).label} · {fmtDate(e.time)}
                    </div>
                  </div>
                </li>
              );
            })}
          </ol>
        </Card>
      </div>
    </>
  );
}

function PeriphCard({ p }: { p: Peripheral }) {
  const brand = vendorBrand(p.vendor);
  const tags: { text: string; cls?: string; icon?: IconName }[] = [];
  if (p.vendor) tags.push({ text: p.vendor, cls: "chip--info" });
  tags.push({ text: BUS_LABEL[p.bus] ?? p.bus, icon: p.bus === "bluetooth" ? "bluetooth" : p.bus === "usb" ? "usb" : undefined });
  if (p.capacity_bytes) tags.push({ text: fmtBytes(p.capacity_bytes) });

  const meta: [string, string][] = [];
  if (p.detail) meta.push(["Tavsif", p.detail]);
  meta.push(["Ulangan", fmtDateTime(p.last_connected_at)]);
  if (p.first_seen_at !== p.last_connected_at) meta.push(["Birinchi marta", fmtDate(p.first_seen_at)]);
  if (p.connect_count > 1) meta.push(["Ulanishlar", `${p.connect_count} marta`]);
  if (p.usb_id) meta.push(["USB ID", p.usb_id]);
  if (p.serial) meta.push(["S/N", p.serial]);

  return (
    <div className="hw-card">
      {brand ? <BrandIcon brand={brand} /> : <PeriphIcon p={p} />}
      <div className="hw-card__body">
        <span className="hw-card__kind">
          <Ic name={periphMeta(p.kind).icon} size="xs" /> {periphMeta(p.kind).label}
        </span>
        <span className="hw-card__model">{p.name}</span>
        <div className="hw-card__tags">
          {tags.map((t) => (
            <span key={t.text} className={`chip ${t.cls ?? "chip--plain"}`}>
              {t.icon && <Ic name={t.icon} size="xs" />}
              {t.text}
            </span>
          ))}
        </div>
        <dl className="hw-card__meta">
          {meta.map(([k, v]) => (
            <FragmentKV key={k} k={k} v={v} />
          ))}
        </dl>
      </div>
    </div>
  );
}

// ------------------------------------------------------------------ Dasturlar

const CHANGE_META = {
  installed: { label: "O'rnatildi", cls: "chip--success" },
  removed: { label: "O'chirildi", cls: "chip--error" },
  updated: { label: "Yangilandi", cls: "chip--info" },
} as const;

function SoftwareTab({ deviceId }: { deviceId: string }) {
  const software = useApi<Software[]>(`/api/devices/${deviceId}/software`);
  const changes = useApi<SoftwareChange[]>(`/api/devices/${deviceId}/software/changes`);
  const [filter, setFilter] = useState("");
  const [cat, setCat] = useState<AppCategory | "">("");

  const all = software.data ?? [];
  const counts = new Map<AppCategory, number>();
  for (const s of all) {
    const c = appMeta(s.name, s.publisher).category;
    counts.set(c, (counts.get(c) ?? 0) + 1);
  }
  const t = filter.toLowerCase();
  const list = all.filter(
    (s) => (!cat || appMeta(s.name, s.publisher).category === cat) && (!t || s.name.toLowerCase().includes(t) || (s.publisher ?? "").toLowerCase().includes(t)),
  );
  const cats = (Object.keys(CATEGORY_META) as AppCategory[]).filter((c) => counts.get(c));
  const totalSize = all.reduce((n, s) => n + (s.size_bytes ?? 0), 0);
  const userOnly = all.filter((s) => s.scope === "user").length;

  return (
    <div className="grid-sw">
      <Card
        title={`O'rnatilgan dasturlar (${all.length})`}
        subtitle={
          totalSize
            ? `Jami ${fmtBytes(totalSize)}${userOnly ? ` · ${userOnly} tasi faqat bitta foydalanuvchi uchun` : ""} · o'yin va masofaviy boshqaruv ajratib ko'rsatiladi`
            : "O'yin va masofaviy boshqaruv dasturlari ajratib ko'rsatiladi"
        }
        loading={software.loading}
        error={software.error}
        actions={
          <input
            type="search"
            placeholder="Nomi yoki ishlab chiqaruvchi…"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            aria-label="Dastur qidirish"
          />
        }
      >
        <div className="cat-chips" role="group" aria-label="Toifa">
          <button aria-pressed={!cat} onClick={() => setCat("")}>
            Barchasi <em>{all.length}</em>
          </button>
          {cats.map((c) => (
            <button key={c} aria-pressed={cat === c} className={WATCH_CATEGORIES.has(c) ? "is-watch" : undefined} onClick={() => setCat(cat === c ? "" : c)}>
              <Ic name={CATEGORY_META[c].icon} size="xs" />
              {CATEGORY_META[c].label} <em>{counts.get(c)}</em>
            </button>
          ))}
        </div>
        <div className="table-wrap tall">
          <table className="table">
            <thead>
              <tr>
                <th>Dastur</th>
                <th>Versiya</th>
                <th className="num">Hajmi</th>
                <th>O'rnatilgan</th>
              </tr>
            </thead>
            <tbody>
              {list.map((s) => {
                const m = appMeta(s.name, s.publisher);
                return (
                  <tr key={`${s.name}|${s.version}`}>
                    <td style={{ whiteSpace: "normal" }}>
                      <div className="app-cell">
                        <AppIcon name={s.name} publisher={s.publisher} iconKey={s.icon_key} />
                        <div>
                          <span className="app-cell__name">{s.name}</span>
                          <div className="sub">
                            {s.publisher ?? "Ishlab chiqaruvchi noma'lum"} · {CATEGORY_META[m.category].label}
                          </div>
                          {(WATCH_CATEGORIES.has(m.category) || s.scope === "user" || s.location) && (
                            <div className="app-cell__tags">
                              {WATCH_CATEGORIES.has(m.category) && <span className="chip chip--xs chip--warning">E'tibor</span>}
                              {s.scope === "user" && (
                                <span
                                  className="chip chip--xs chip--plain"
                                  title="Dastur faqat bitta foydalanuvchi profiliga o'rnatilgan (administrator ruxsatisiz)"
                                >
                                  <Ic name="user" size="xs" /> Faqat foydalanuvchi
                                </span>
                              )}
                              {s.location && (
                                <span className="app-cell__path" title={s.location}>
                                  <Ic name="folder" size="xs" /> {s.location}
                                </span>
                              )}
                            </div>
                          )}
                        </div>
                      </div>
                    </td>
                    <td className="mono small">{s.version || "—"}</td>
                    <td className="num muted">{s.size_bytes ? fmtBytes(s.size_bytes) : "—"}</td>
                    <td className="muted">{fmtInstalledOn(s.installed_on)}</td>
                  </tr>
                );
              })}
              {!list.length && (
                <tr>
                  <td colSpan={4} className="muted center">
                    Topilmadi
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>
      <Card
        title="O'zgarishlar tarixi"
        subtitle="O'rnatilgan, o'chirilgan va yangilangan dasturlar"
        loading={changes.loading}
        error={changes.error}
        empty={!changes.data?.length}
        emptyText="Ro'yxatga olingandan beri dastur o'rnatilmagan, o'chirilmagan va yangilanmagan"
      >
        <div className="table-wrap tall">
          <table className="table">
            <tbody>
              {changes.data?.map((c, i) => (
                <tr key={i}>
                  <td className="muted">{fmtDateTime(c.detected_at)}</td>
                  <td style={{ whiteSpace: "normal" }}>
                    <div className="app-cell">
                      <AppIcon name={c.name} size="s" />
                      <div>
                        <span className="app-cell__name">{c.name}</span>
                        <div className="sub mono">{c.version}</div>
                      </div>
                    </div>
                  </td>
                  <td>
                    <span className={`chip ${CHANGE_META[c.change].cls}`}>{CHANGE_META[c.change].label}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}

/** Windows registridagi "20240115" yoki ISO sana → "15.01.2024" */
function fmtInstalledOn(v: string | null): string {
  if (!v) return "—";
  const m = /^(\d{4})(\d{2})(\d{2})$/.exec(v);
  if (m) return `${m[3]}.${m[2]}.${m[1]}`;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? v : fmtDate(d.toISOString());
}

// ------------------------------------------------------------------ Boshqaruv

const COMMANDS = [
  { command: "resend_inventory", label: "Inventarni qayta yuborish", hint: "Hardware va dasturlar ro'yxatini hozir yangilaydi" },
  { command: "update", label: "Yangilanishni tekshirish", hint: "Agent yangi versiyani darhol so'raydi" },
] as const;

function ManageTab({ device, onChanged }: { device: Device; onChanged: () => void }) {
  const allowed = useCan();
  const [message, setMessage] = useState<string | null>(null);
  const [code, setCode] = useState<{ code: string; expires_at: string } | null>(null);

  const run = async (fn: () => Promise<unknown>, ok: string) => {
    setMessage(null);
    try {
      await fn();
      setMessage(ok);
    } catch (e) {
      setMessage((e as Error).message);
    }
  };

  const toggleCondition = () =>
    run(async () => {
      await api(`/api/devices/${device.id}`, { method: "PATCH", body: { condition: device.condition === "working" ? "broken" : "working" } });
      onChanged();
    }, "Saqlandi");

  return (
    <div className="grid-2">
      {allowed("devices.edit") && (
        <Card title="Texnik holati">
          <p>
            Hozir: <ConditionBadge condition={device.condition} />
          </p>
          <button className="btn" onClick={toggleCondition}>
            {device.condition === "working" ? "Nosoz deb belgilash" : "Ishchi deb belgilash"}
          </button>
        </Card>
      )}

      {allowed("devices.command") && (
        <Card title="Buyruqlar" subtitle="Kompyuter onlayn bo'lsa darhol, aks holda ulanganda bajariladi">
          <div className="stack">
            {COMMANDS.map((c) => (
              <div key={c.command} className="row-between">
                <span>
                  {c.label}
                  <br />
                  <span className="muted small">{c.hint}</span>
                </span>
                <button
                  className="btn-ghost"
                  onClick={() =>
                    run(() => api(`/api/devices/${device.id}/commands`, { method: "POST", body: { command: c.command } }), "Buyruq navbatga qo'yildi")
                  }
                >
                  Yuborish
                </button>
              </div>
            ))}
          </div>
        </Card>
      )}

      {allowed("devices.uninstall") && (
        <Card title="Agentni o'chirish uchun ruxsat kodi" subtitle="Bir martalik, faqat shu kompyuter uchun, 1 soat amal qiladi">
          {code ? (
            <>
              <textarea className="code" readOnly value={code.code} rows={4} onFocus={(e) => e.currentTarget.select()} />
              <p className="muted small">Amal qilish muddati: {fmtDateTime(code.expires_at)}. Kodni texnik xodimga xavfsiz kanal orqali bering.</p>
            </>
          ) : (
            <button
              className="btn"
              onClick={() => run(async () => setCode(await api(`/api/devices/${device.id}/uninstall-code`, { method: "POST" })), "Kod yaratildi")}
            >
              Kod yaratish
            </button>
          )}
        </Card>
      )}
      {message && <p className="notice">{message}</p>}
    </div>
  );
}
