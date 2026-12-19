import { useState } from "react";
import { useParams } from "react-router-dom";
import { api, qs } from "../api/client";
import type { Alert, AppUsage, Component, Device, Software, SoftwareChange, Timeline as TimelineData, UptimeBucket } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { usePageMeta } from "../components/PageMeta";
import { BarList } from "../components/charts/BarList";
import { ColumnChart } from "../components/charts/ColumnChart";
import { Timeline, TimelineTable } from "../components/charts/Timeline";
import { RangePicker } from "../components/RangePicker";
import { StatTile } from "../components/StatTile";
import { ConditionBadge, Icon, SEGMENT_META, StatusBadge } from "../components/Status";
import { useApi } from "../hooks/useApi";
import { useLiveStatus } from "../hooks/LiveStatus";
import { rangeQuery, useRange } from "../hooks/useRange";
import { fmtAgo, fmtBytes, fmtNumber, fmtDate, fmtDateTime, fmtDayShort, fmtDuration, fmtMonth, fmtTime, toHours } from "../lib/format";
import { addDays, rangeDays, type DateRange } from "../lib/range";
import { ALERT_LABEL } from "../lib/labels";

type Tab = "activity" | "software" | "hardware" | "manage";
const TABS: { key: Tab; label: string }[] = [
  { key: "activity", label: "Faollik" },
  { key: "software", label: "Dasturlar" },
  { key: "hardware", label: "Qurilmalar" },
  { key: "manage", label: "Boshqaruv" },
];

export function DevicePage() {
  const { id = "" } = useParams();
  const [tab, setTab] = useState<Tab>("activity");
  const device = useApi<Device>(`/api/devices/${id}`);
  const { overrides } = useLiveStatus();
  usePageMeta({ title: device.data?.hostname ?? "Kompyuter", crumbs: [{ label: "Kompyuterlar", to: "/devices" }] });

  if (device.error) return <p className="error">{device.error}</p>;
  const d = device.data;
  if (!d) return <p className="muted">Yuklanmoqda…</p>;

  return (
    <>
      <div className="page-head">
        <p>
          {d.os_version} · agent {d.agent_version ?? "—"} · ro'yxatga olingan {fmtDate(d.enrolled_at)}
        </p>
        <div className="head-badges">
          <StatusBadge status={overrides.get(d.id) ?? d.status} />
          <span className="muted small">oxirgi aloqa: {fmtAgo(d.last_seen_at)}</span>
          <ConditionBadge condition={d.condition} />
        </div>
      </div>

      <div className="tabs" role="tablist">
        {TABS.map((t) => (
          <button key={t.key} role="tab" aria-selected={tab === t.key} className={tab === t.key ? "tab active" : "tab"} onClick={() => setTab(t.key)}>
            {t.label}
          </button>
        ))}
      </div>

      {tab === "activity" && <ActivityTab deviceId={d.id} />}
      {tab === "software" && <SoftwareTab deviceId={d.id} />}
      {tab === "hardware" && <HardwareTab deviceId={d.id} />}
      {tab === "manage" && <ManageTab device={d} onChanged={device.reload} />}
    </>
  );
}

// ------------------------------------------------------------------ Faollik

const MAX_TIMELINE_DAYS = 31;

/** Oraliqqa qarab ustun o'lchami: 2 kungacha — soat, 3 oygacha — kun, undan ko'p — oy. */
function bucketFor(r: DateRange): "hour" | "day" | "month" {
  const days = rangeDays(r);
  return days <= 2 ? "hour" : days <= 92 ? "day" : "month";
}

function ActivityTab({ deviceId }: { deviceId: string }) {
  const [range, setRange] = useRange("7d");
  // Timeline batafsil (daqiqa aniqligi) — ko'pi bilan oxirgi 31 kun
  const tlFrom = new Date(Math.max(range.from.getTime(), addDays(range.to, -MAX_TIMELINE_DAYS).getTime()));
  const timeline = useApi<TimelineData>(`/api/devices/${deviceId}/timeline${qs({ from: tlFrom.toISOString(), to: range.to.toISOString() })}`);

  const bucket = bucketFor(range);
  const uptime = useApi<UptimeBucket[]>(`/api/devices/${deviceId}/uptime${qs({ ...rangeQuery(range), bucket })}`);
  const usage = useApi<AppUsage[]>(`/api/devices/${deviceId}/usage${qs({ ...rangeQuery(range), limit: 20 })}`);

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
          {(["on", "on_no_connection", "off"] as const).map((s) => (
            <StatTile key={s} label={SEGMENT_META[s].label} icon={<Icon name={SEGMENT_META[s].icon} color={SEGMENT_META[s].color} />} value={fmtDuration(totals[s])} />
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

        <Card
          title="Dasturlar ishlatilishi"
          subtitle="Oynasi faol (oldingi planda) bo'lgan vaqt; 5 daqiqadan ortiq harakatsizlik hisoblanmaydi"
          loading={usage.loading}
          error={usage.error}
          empty={!usage.data?.length}
        >
          <BarList items={(usage.data ?? []).map((u) => ({ key: u.app_name, label: u.app_name, value: u.seconds }))} format={fmtDuration} />
        </Card>
      </div>
    </>
  );
}

// ------------------------------------------------------------------ Dasturlar

const CHANGE_LABEL = { installed: "O'rnatildi", removed: "O'chirildi", updated: "Yangilandi" } as const;

function SoftwareTab({ deviceId }: { deviceId: string }) {
  const software = useApi<Software[]>(`/api/devices/${deviceId}/software`);
  const changes = useApi<SoftwareChange[]>(`/api/devices/${deviceId}/software/changes`);
  const [filter, setFilter] = useState("");
  const list = (software.data ?? []).filter((s) => s.name.toLowerCase().includes(filter.toLowerCase()));

  return (
    <div className="grid-2">
      <Card
        title={`O'rnatilgan dasturlar (${software.data?.length ?? 0})`}
        loading={software.loading}
        error={software.error}
        actions={<input type="search" placeholder="Qidirish…" value={filter} onChange={(e) => setFilter(e.target.value)} />}
      >
        <div className="table-wrap tall">
          <table className="table">
            <thead>
              <tr>
                <th>Nomi</th>
                <th>Versiya</th>
                <th>Ishlab chiqaruvchi</th>
              </tr>
            </thead>
            <tbody>
              {list.map((s) => (
                <tr key={`${s.name}|${s.version}`}>
                  <td>{s.name}</td>
                  <td className="mono">{s.version}</td>
                  <td className="muted">{s.publisher ?? "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
      <Card title="O'zgarishlar tarixi" loading={changes.loading} error={changes.error} empty={!changes.data?.length}>
        <div className="table-wrap tall">
          <table className="table">
            <tbody>
              {changes.data?.map((c, i) => (
                <tr key={i}>
                  <td className="muted">{fmtDateTime(c.detected_at)}</td>
                  <td>{CHANGE_LABEL[c.change]}</td>
                  <td>{c.name}</td>
                  <td className="mono">{c.version}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}

// ------------------------------------------------------------------ Qurilmalar (hardware)

const KIND_LABEL: Record<string, string> = {
  cpu: "Protsessor", motherboard: "Ona plata", ram: "Operativ xotira", disk: "Disk", gpu: "Videokarta", nic: "Tarmoq kartasi",
};

function HardwareTab({ deviceId }: { deviceId: string }) {
  const hw = useApi<{ components: Component[]; alerts: Alert[] }>(`/api/devices/${deviceId}/hardware`);
  const [busy, setBusy] = useState<number | null>(null);

  const resolve = async (alertId: number) => {
    setBusy(alertId);
    try {
      await api(`/api/devices/${deviceId}/alerts/${alertId}/resolve`, { method: "POST" });
      hw.reload();
    } finally {
      setBusy(null);
    }
  };

  return (
    <>
      <Card title="Ogohlantirishlar" loading={hw.loading} error={hw.error} empty={!hw.data?.alerts.length}>
        <div className="table-wrap">
          <table className="table">
            <tbody>
              {hw.data?.alerts.map((a) => (
                <tr key={a.id}>
                  <td className="muted">{fmtDateTime(a.occurred_at)}</td>
                  <td>
                    {!a.resolved_at && <Icon name="alert" color="var(--status-serious)" />} {ALERT_LABEL[a.kind] ?? a.kind}
                  </td>
                  <td className="mono small">{describeAlert(a.details)}</td>
                  <td>
                    {a.resolved_at ? (
                      <span className="muted">Ko'rib chiqilgan</span>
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

      <Card title="Komponentlar" subtitle="Olib tashlangan qismlar tarix uchun saqlanadi" loading={hw.loading}>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Turi</th>
                <th>Model</th>
                <th>Seriya raqami</th>
                <th>Joyi</th>
                <th className="num">Hajmi</th>
                <th>Birinchi ko'rilgan</th>
                <th>Holat</th>
              </tr>
            </thead>
            <tbody>
              {hw.data?.components.map((c, i) => (
                <tr key={i} className={c.removed_at ? "row-removed" : undefined}>
                  <td>{KIND_LABEL[c.kind] ?? c.kind}</td>
                  <td>{c.model || "—"}</td>
                  <td className="mono">{c.serial || "—"}</td>
                  <td className="muted">{c.slot || "—"}</td>
                  <td className="num">{fmtBytes(c.capacity_bytes)}</td>
                  <td className="muted">{fmtDate(c.first_seen_at)}</td>
                  <td>{c.removed_at ? `Olib tashlangan ${fmtDate(c.removed_at)}` : "O'rnatilgan"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  );
}

function describeAlert(details: Record<string, unknown>): string {
  const pick = (o: unknown) => (o && typeof o === "object" ? [(o as Record<string, string>).model, (o as Record<string, string>).serial].filter(Boolean).join(" · ") : "");
  if (details.old || details.new) return `${pick(details.old)} → ${pick(details.new)}`;
  if (details.component) return pick(details.component);
  return Object.entries(details)
    .map(([k, v]) => `${k}: ${typeof v === "object" ? JSON.stringify(v) : String(v)}`)
    .join(", ");
}

// ------------------------------------------------------------------ Boshqaruv

const COMMANDS = [
  { command: "resend_inventory", label: "Inventarni qayta yuborish", hint: "Hardware va dasturlar ro'yxatini hozir yangilaydi" },
  { command: "update", label: "Yangilanishni tekshirish", hint: "Agent yangi versiyani darhol so'raydi" },
] as const;

function ManageTab({ device, onChanged }: { device: Device; onChanged: () => void }) {
  const user = useUser();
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
      <Card title="Texnik holati">
        <p>
          Hozir: <ConditionBadge condition={device.condition} />
        </p>
        <button className="btn" onClick={toggleCondition}>
          {device.condition === "working" ? "Nosoz deb belgilash" : "Ishchi deb belgilash"}
        </button>
      </Card>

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
                onClick={() => run(() => api(`/api/devices/${device.id}/commands`, { method: "POST", body: { command: c.command } }), "Buyruq navbatga qo'yildi")}
              >
                Yuborish
              </button>
            </div>
          ))}
        </div>
      </Card>

      {(user.role === "republic" || user.role === "region") && (
        <Card title="Agentni o'chirish uchun ruxsat kodi" subtitle="Bir martalik, faqat shu kompyuter uchun, 1 soat amal qiladi">
          {code ? (
            <>
              <textarea className="code" readOnly value={code.code} rows={4} onFocus={(e) => e.currentTarget.select()} />
              <p className="muted small">Amal qilish muddati: {fmtDateTime(code.expires_at)}. Kodni texnik xodimga xavfsiz kanal orqali bering.</p>
            </>
          ) : (
            <button
              className="btn"
              onClick={() =>
                run(async () => setCode(await api(`/api/devices/${device.id}/uninstall-code`, { method: "POST" })), "Kod yaratildi")
              }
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
