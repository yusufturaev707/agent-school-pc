import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, qsMulti } from "../api/client";
import type { EventItem, EventStats } from "../api/types";
import { Card } from "../components/Card";
import { Columns } from "../components/charts/Columns";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Sheet, Stat } from "../components/ui";
import { useApi, useRefresh } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { downloadCsv } from "../lib/csv";
import { describeEvent, LEVEL_LABEL, REASON_LABEL, TYPE_LABEL } from "../lib/events";
import { fmtAgo, fmtDateTime, fmtDayShort, fmtNumber, fmtPercent, fmtTime, TIME_ZONE } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL } from "../lib/labels";
import { LEVEL_COLOR, LEVEL_ORDER, type EventLevel } from "../lib/severity";

/** Vaqt oralig'i variantlari. "today" — Toshkent vaqti bilan bugun 00:00 dan. */
const TIMES = [
  { key: "15m", label: "Oxirgi 15 daqiqa", ms: 15 * 60_000 },
  { key: "1h", label: "Oxirgi 1 soat", ms: 60 * 60_000 },
  { key: "today", label: "Bugun", ms: 0 },
  { key: "24h", label: "Oxirgi 24 soat", ms: 24 * 60 * 60_000 },
  { key: "7d", label: "Oxirgi 7 kun", ms: 7 * 24 * 60 * 60_000 },
] as const;
type TimeKey = (typeof TIMES)[number]["key"];

const TYPES: EventItem["type"][] = ["status", "alert", "log"];
const PAGE = 100;
const LIVE_MS = 15_000;

const ymdFmt = new Intl.DateTimeFormat("en-CA", { timeZone: TIME_ZONE, year: "numeric", month: "2-digit", day: "2-digit" });

function sinceFor(key: TimeKey, now: number): string {
  if (key === "today") return `${ymdFmt.format(now)}T00:00:00+05:00`; // O'zbekistonda yozgi vaqt yo'q
  const t = TIMES.find((x) => x.key === key)!;
  return new Date(now - t.ms).toISOString();
}

type Children = { level: "region" | "district" | "school" | null; items: { id: number; name: string }[] };
const AREA_LABEL: Record<string, string> = { region: "Viloyat", district: "Tuman", school: "Maktab" };
const AREA_ALL: Record<string, string> = { region: "Barcha viloyatlar", district: "Barcha tumanlar", school: "Barcha maktablar" };

/**
 * Loglar: barcha agentlardan kelgan hodisalar — holat o'zgarishlari, ogohlantirishlar va agent xatolari.
 * Jonli rejimda har 15 soniyada (va jonli xabar kelganda) yangilanadi. Filtrlar URL'da saqlanadi.
 */
export function LogsPage() {
  usePageMeta({ title: "Loglar", crumbs: [{ label: "Nazorat" }] });
  const [params, setParams] = useSearchParams();
  const time = (TIMES.some((t) => t.key === params.get("t")) ? params.get("t") : "today") as TimeKey;
  const type = TYPES.includes(params.get("type") as EventItem["type"]) ? (params.get("type") as EventItem["type"]) : "";
  const levels = params.getAll("sev").filter((l): l is EventLevel => LEVEL_ORDER.includes(l as EventLevel));
  const area = params.get("area") ?? "";
  const q = params.get("q") ?? "";

  const setParam = (key: string, value: string | string[]) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p);
        n.delete(key);
        (Array.isArray(value) ? value : [value]).forEach((v) => v && n.append(key, v));
        return n;
      },
      { replace: true },
    );

  // Qidiruv: yozish tugagach 300 ms o'tib URL'ga tushadi (har harfda so'rov ketmasin).
  const [qInput, setQInput] = useState(q);
  useEffect(() => {
    if (qInput.trim() === q) return;
    const t = window.setTimeout(() => setParam("q", qInput.trim()), 300);
    return () => window.clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [qInput]);

  // Jonli rejim: `now` yangilansa — "oxirgi N daqiqa" oralig'i siljiydi va ikkala so'rov qayta ketadi.
  const [live, setLive] = useState(true);
  const liveRef = useRef(live);
  liveRef.current = live;
  const [now, setNow] = useState(() => Date.now());
  const tick = useCallback(() => liveRef.current && setNow(Date.now()), []);
  useRefresh(live ? LIVE_MS : 0, tick);
  useReloadOnLive(tick);

  const children = useApi<Children>("/api/hierarchy/children");
  const childLevel = children.data?.level ?? null;

  const filter = {
    level: area && childLevel ? childLevel : undefined,
    id: area && childLevel ? area : undefined,
    since: sinceFor(time, now),
    type: type || undefined,
    q: q || undefined,
  };
  // Statistika darajadan boshqa filtrlar bilan: daraja chiplari har darajada nechta borligini ko'rsatadi.
  const stats = useApi<EventStats>(`/api/events/stats${qsMulti(filter)}`);
  const listPath = `/api/events${qsMulti({ ...filter, severity: levels, limit: PAGE })}`;
  const list = useApi<{ items: EventItem[] }>(listPath);

  // "Ko'proq yuklash" — keyingi sahifalar. Filtr (yoki jonli oraliq) o'zgarsa — tozalanadi.
  const [more, setMore] = useState<EventItem[]>([]);
  const [exhausted, setExhausted] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  useEffect(() => {
    setMore([]);
    setExhausted(false);
  }, [listPath]);

  const first = list.data?.items ?? [];
  const rows = [...first, ...more];
  const canMore = !exhausted && first.length === PAGE && rows.length > 0;
  const loadMore = async () => {
    const last = rows[rows.length - 1];
    setLoadingMore(true);
    setLive(false); // ro'yxat siljimasin: ko'proq yuklanganda jonli rejim to'xtaydi
    try {
      const r = await api<{ items: EventItem[] }>(`/api/events${qsMulti({ ...filter, severity: levels, until: last.time, limit: PAGE })}`);
      setMore((m) => [...m, ...r.items]);
      if (r.items.length < PAGE) setExhausted(true);
    } finally {
      setLoadingMore(false);
    }
  };

  const [chosen, setChosen] = useState<EventItem | null>(null);
  const totals = stats.data?.totals;
  const buckets = stats.data?.buckets ?? [];
  const daily = (stats.data?.step_seconds ?? 0) >= 86_400;
  const shown = levels.length ? LEVEL_ORDER.filter((l) => levels.includes(l)) : LEVEL_ORDER;
  const timeLabel = TIMES.find((t) => t.key === time)!.label;

  return (
    <>
      <div className="page-head">
        <p>
          Barcha agentlardan kelgan hodisalar: holat o'zgarishlari, ogohlantirishlar va agent xatolari.
          {live ? " Jonli rejimda yangi yozuvlar o'zi qo'shiladi." : " Jonli yangilanish to'xtatilgan."}
        </p>
        <button className="btn-ghost" aria-pressed={live} onClick={() => (live ? setLive(false) : (setNow(Date.now()), setLive(true)))}>
          <Ic name={live ? "pause" : "play"} size="xs" /> {live ? "Jonli: yoniq" : "Jonli: to'xtatilgan"}
        </button>
      </div>

      <section className="stat-strip" aria-live="polite" aria-busy={stats.loading && !stats.data}>
        <Stat label={timeLabel} value={totals ? fmtNumber(totals.total) : "—"} sub="hodisa" />
        {LEVEL_ORDER.map((l) => (
          <Stat
            key={l}
            label={LEVEL_LABEL[l]}
            color={LEVEL_COLOR[l]}
            value={totals ? fmtNumber(totals[l]) : "—"}
            sub={totals?.total ? `${fmtPercent((totals[l] / totals.total) * 100)} ulush` : "—"}
          />
        ))}
        <Stat label="Oxirgi daqiqa" value={stats.data ? fmtNumber(stats.data.last_minute) : "—"} sub="yangi hodisa" />
      </section>

      <Card
        title="Vaqt bo'yicha hodisalar"
        subtitle={`${timeLabel} · ${stepLabel(stats.data?.step_seconds)} · daraja bo'yicha`}
        loading={stats.loading && !stats.data}
        error={stats.error}
        empty={totals?.total === 0}
        table={
          <table className="table table--dense">
            <thead>
              <tr>
                <th>Vaqt</th>
                {shown.map((l) => (
                  <th key={l} className="num">
                    {LEVEL_LABEL[l]}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {buckets.map((b) => (
                <tr key={b.time}>
                  <td>{fmtDateTime(b.time)}</td>
                  {shown.map((l) => (
                    <td key={l} className="num">
                      {fmtNumber(b[l])}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        }
      >
        <Columns
          x={buckets.map((b) => ({ key: b.time, label: daily ? fmtDayShort(b.time) : fmtTime(b.time), title: fmtDateTime(b.time) }))}
          series={[...shown].reverse().map((l) => ({ key: l, label: LEVEL_LABEL[l], color: LEVEL_COLOR[l], values: buckets.map((b) => b[l]) }))}
          format={fmtNumber}
          height={200}
        />
      </Card>

      <section className="card toolbar filterbar" aria-label="Filtrlar">
        <div className="chips" role="group" aria-label="Daraja">
          {LEVEL_ORDER.map((l) => {
            const on = levels.includes(l);
            return (
              <button key={l} type="button" className={on ? "chip active" : "chip"} aria-pressed={on} onClick={() => setParam("sev", on ? levels.filter((x) => x !== l) : [...levels, l])}>
                {on ? <Ic name="check" size="xs" /> : <i className="sw" style={{ background: LEVEL_COLOR[l] }} />}
                {LEVEL_LABEL[l]} <span className="muted num">{totals ? fmtNumber(totals[l]) : ""}</span>
              </button>
            );
          })}
        </div>
        <label className="select-field">
          <span>Turi</span>
          <select value={type} onChange={(e) => setParam("type", e.target.value)}>
            <option value="">Barcha turlar</option>
            {TYPES.map((t) => (
              <option key={t} value={t}>
                {TYPE_LABEL[t]}
              </option>
            ))}
          </select>
        </label>
        {childLevel && (
          <label className="select-field">
            <span>{AREA_LABEL[childLevel]}</span>
            <select value={area} onChange={(e) => setParam("area", e.target.value)}>
              <option value="">{AREA_ALL[childLevel]}</option>
              {children.data?.items.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="select-field">
          <span>Vaqt</span>
          <select value={time} onChange={(e) => setParam("t", e.target.value)}>
            {TIMES.map((t) => (
              <option key={t.key} value={t.key}>
                {t.label}
              </option>
            ))}
          </select>
        </label>
        <label className="select-field grow">
          <span>Qidiruv</span>
          <input type="search" value={qInput} onChange={(e) => setQInput(e.target.value)} placeholder="Kompyuter yoki maktab nomi" />
        </label>
      </section>

      <Card
        title="Hodisalar jurnali"
        subtitle={`${fmtNumber(rows.length)} ta yozuv${canMore ? " (yana bor)" : ""} · ${live ? "jonli yangilanmoqda" : "to'xtatilgan"}`}
        loading={list.loading && !list.data}
        error={list.error}
        empty={rows.length === 0}
        actions={
          <button
            className="btn-ghost btn-sm"
            disabled={rows.length === 0}
            onClick={() =>
              downloadCsv(
                `loglar ${ymdFmt.format(now)}.csv`,
                ["Vaqt", "Daraja", "Turi", "Hodisa", "Tafsilot", "Kompyuter", "Maktab", "Tuman", "Hudud"],
                rows.map((e) => {
                  const d = describeEvent(e);
                  return [fmtDateTime(e.time), LEVEL_LABEL[e.level], TYPE_LABEL[e.type], d.title, d.detail, e.hostname, e.school_name, e.district_name, e.region_name];
                }),
              )
            }
          >
            <Ic name="download" size="xs" /> CSV
          </button>
        }
      >
        <div className="table-wrap tall">
          <table className="table table--dense">
            <thead>
              <tr>
                <th>Vaqt</th>
                <th>Daraja</th>
                <th>Turi</th>
                <th>Hodisa</th>
                <th>Kompyuter</th>
                <th>Joylashuv</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((e, i) => {
                const d = describeEvent(e);
                return (
                  <tr key={`${e.time}-${e.device_id}-${e.type}-${i}`} className="is-clickable" tabIndex={0} onClick={() => setChosen(e)} onKeyDown={(k) => k.key === "Enter" && setChosen(e)}>
                    <td>
                      <span className="mono">{fmtTime(e.time)}</span>
                      <div className="sub">{fmtAgo(e.time)}</div>
                    </td>
                    <td>
                      <LevelChip level={e.level} />
                    </td>
                    <td>
                      <span className="row">
                        <Ic name={d.icon} size="xs" /> {TYPE_LABEL[e.type]}
                      </span>
                    </td>
                    <td className="ellipsis-cell">
                      <b>{d.title}</b>
                      {d.detail && <div className="sub">{d.detail}</div>}
                    </td>
                    <td>
                      <Link className="mono" to={`/devices/${e.device_id}`} onClick={(ev) => ev.stopPropagation()}>
                        {e.hostname}
                      </Link>
                    </td>
                    <td>
                      {e.school_name}
                      <div className="sub">
                        {e.district_name}, {e.region_name}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {canMore && (
          <div className="load-more">
            <button className="btn-ghost" onClick={loadMore} disabled={loadingMore}>
              {loadingMore ? "Yuklanmoqda…" : `Yana ${PAGE} ta yuklash`}
            </button>
          </div>
        )}
      </Card>

      {chosen && <EventSheet e={chosen} onClose={() => setChosen(null)} />}
    </>
  );
}

function stepLabel(sec: number | undefined): string {
  if (!sec) return "";
  if (sec >= 86_400) return "kunlik";
  if (sec >= 3_600) return "soatlik";
  return `${Math.round(sec / 60)} daqiqalik`;
}

export function LevelChip({ level }: { level: EventLevel }) {
  return (
    <span className="chip chip--plain">
      <i className="sw" style={{ background: LEVEL_COLOR[level] }} />
      {LEVEL_LABEL[level]}
    </span>
  );
}

/** Bitta hodisa tafsiloti (o'ng panel). */
function EventSheet({ e, onClose }: { e: EventItem; onClose: () => void }) {
  const d = describeEvent(e);
  return (
    <Sheet
      title={d.title}
      onClose={onClose}
      footer={
        <>
          <Link className="btn" to={`/devices/${e.device_id}`}>
            <Ic name="external" size="xs" /> Kompyuter kartasi
          </Link>
          {e.type === "alert" && (
            <Link className="btn-ghost" to={`/alerts?status=all&q=${encodeURIComponent(e.hostname)}`}>
              Xavflarda ko'rish
            </Link>
          )}
        </>
      }
    >
      <div className="row row--wrap">
        <LevelChip level={e.level} />
        <span className="chip">
          <Ic name={d.icon} size="xs" /> {TYPE_LABEL[e.type]}
        </span>
      </div>
      <dl className="kv">
        <dt>Vaqt</dt>
        <dd>
          {fmtDateTime(e.time)}
          <div className="sub">{fmtAgo(e.time)}</div>
        </dd>
        {e.type === "status" && (
          <>
            <dt>Sabab</dt>
            <dd>{REASON_LABEL[e.message ?? ""] ?? (e.message || "—")}</dd>
          </>
        )}
        {e.type === "alert" && (
          <>
            <dt>Ogohlantirish</dt>
            <dd>
              {ALERT_LABEL[e.kind] ?? e.kind}
              <div className="sub">{CATEGORY_LABEL[e.category ?? ""] ?? e.category}</div>
            </dd>
          </>
        )}
        {e.type === "log" && (
          <>
            <dt>Agent logi</dt>
            <dd className="mono pre-wrap">{e.message || "—"}</dd>
            <dt>Log darajasi</dt>
            <dd className="mono">{e.kind}</dd>
          </>
        )}
        <dt>Kompyuter</dt>
        <dd className="mono">{e.hostname}</dd>
        <dt>Maktab</dt>
        <dd>{e.school_name}</dd>
        <dt>Tuman</dt>
        <dd>{e.district_name}</dd>
        <dt>Hudud</dt>
        <dd>{e.region_name}</dd>
      </dl>
      <p className="muted small">Holat o'zgarishlari 13 oy, agent loglari 3 oy saqlanadi. Shaxsga oid ma'lumot yig'ilmaydi.</p>
    </Sheet>
  );
}
