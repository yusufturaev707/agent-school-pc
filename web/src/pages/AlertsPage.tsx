import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { api, qs, qsMulti } from "../api/client";
import type { AlertItem, AlertList, AlertSeverity, AlertSummary } from "../api/types";
import { useCan } from "../auth/AuthContext";
import { AlertKinds } from "../components/AlertKinds";
import { Card } from "../components/Card";
import { BarList } from "../components/charts/BarList";
import { Columns } from "../components/charts/Columns";
import { SERIES } from "../components/charts/palette";
import { RegionMap } from "../components/charts/RegionMap";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { RangePicker } from "../components/RangePicker";
import { StatusBadge } from "../components/Status";
import { Sheet, Stat, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { useRange } from "../hooks/useRange";
import { downloadCsv } from "../lib/csv";
import { fmtAgo, fmtBytes, fmtDateTime, fmtDayShort, fmtNumber, isoDay } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL, COMPONENT_LABEL } from "../lib/labels";
import { addDays } from "../lib/range";
import { SEVERITY_META, SEVERITY_ORDER } from "../lib/severity";

const CATEGORIES = ["hardware", "tamper", "update"] as const;
const STATUSES = [
  { key: "open", label: "Hal qilinmagan" },
  { key: "resolved", label: "Hal qilingan" },
  { key: "all", label: "Barchasi" },
] as const;
type StatusKey = (typeof STATUSES)[number]["key"];
const PAGE = 50;

type Children = { level: "region" | "district" | "school" | null; items: { id: number; name: string }[] };
const AREA_LABEL: Record<string, string> = { region: "Viloyat", district: "Tuman", school: "Maktab" };
const AREA_ALL: Record<string, string> = { region: "Barcha viloyatlar", district: "Barcha tumanlar", school: "Barcha maktablar" };
const BY_CHILD: Record<string, string> = { region: "Viloyatlar bo'yicha", district: "Tumanlar bo'yicha", school: "Maktablar bo'yicha" };

/**
 * Xavflar: hardware o'zgarishi, himoya buzilishi va yangilanish xatolari. Har birini ko'rib chiqib
 * "hal qilindi" deb yopish mumkin. Daraja (kritik / yuqori / o'rta / past) — ogohlantirish turidan.
 * Filtrlar URL'da: havolani ulashsa, o'sha ko'rinish ochiladi.
 */
export function AlertsPage() {
  usePageMeta({ title: "Xavflar", crumbs: [{ label: "Nazorat" }] });
  const navigate = useNavigate();
  const allowed = useCan();
  // Kunlik dinamika yig'ma tahlil so'rovi bilan quriladi — monitoring yoki tahlil ruxsati kerak
  const canTrend = allowed("dashboard.view", "analytics.view");
  const [toast, showToast] = useToast();
  const [params, setParams] = useSearchParams();
  const status = (STATUSES.some((s) => s.key === params.get("status")) ? params.get("status") : "open") as StatusKey;
  const severities = params.getAll("sev").filter((s): s is AlertSeverity => SEVERITY_ORDER.includes(s as AlertSeverity));
  const category = CATEGORIES.includes(params.get("category") as (typeof CATEGORIES)[number]) ? params.get("category")! : "";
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

  const [qInput, setQInput] = useState(q);
  useEffect(() => {
    if (qInput.trim() === q) return;
    const t = window.setTimeout(() => setParam("q", qInput.trim()), 300);
    return () => window.clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [qInput]);

  const children = useApi<Children>("/api/hierarchy/children");
  const childLevel = children.data?.level ?? null;
  const filter = {
    level: area && childLevel ? childLevel : undefined,
    id: area && childLevel ? area : undefined,
    status,
    category: category || undefined,
    severity: severities,
    q: q || undefined,
  };
  const summary = useApi<AlertSummary>(`/api/alerts/summary${qsMulti(filter)}`, { refreshMs: 60_000 });
  const listPath = `/api/alerts${qsMulti({ ...filter, limit: PAGE })}`;
  const list = useApi<AlertList>(listPath, { refreshMs: 60_000 });
  const reloadAll = useCallback(() => {
    summary.reload();
    list.reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [summary.reload, list.reload]);
  useReloadOnLive(reloadAll);

  // Keyingi sahifalar (kursor bilan). Filtr o'zgarsa — tozalanadi.
  const [more, setMore] = useState<AlertItem[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);
  useEffect(() => {
    setMore([]);
    setCursor(null);
  }, [listPath]);
  const rows = [...(list.data?.items ?? []), ...more];
  const nextCursor = more.length ? cursor : (list.data?.next_cursor ?? null);
  const loadMore = async () => {
    if (!nextCursor) return;
    setLoadingMore(true);
    try {
      const r = await api<AlertList>(`/api/alerts${qsMulti({ ...filter, limit: PAGE, cursor: nextCursor })}`);
      setMore((m) => [...m, ...r.items]);
      setCursor(r.next_cursor);
    } catch (e) {
      showToast((e as Error).message);
    } finally {
      setLoadingMore(false);
    }
  };

  const [chosen, setChosen] = useState<AlertItem | null>(null);
  const resolve = async (a: AlertItem) => {
    try {
      await api(`/api/devices/${a.device_id}/alerts/${a.id}/resolve`, { method: "POST" });
      showToast(`${a.hostname}: hal qilindi deb belgilandi`);
      setChosen(null);
      setMore([]);
      reloadAll();
    } catch (e) {
      showToast((e as Error).message);
    }
  };

  const s = summary.data;
  const sevCount = s?.severity_counts;
  const matching = sevCount ? (severities.length ? severities : SEVERITY_ORDER).reduce((n, k) => n + sevCount[k], 0) : null;

  return (
    <>
      <div className="page-head">
        <p>Xavfsizlik va texnik ogohlantirishlar. Har birini ko'rib chiqing va hal qilingan deb yoping.</p>
        <nav className="pills" aria-label="Bog'liq bo'limlar">
          <Link className="pill" to="/logs?type=alert">
            Loglarda
          </Link>
          <Link className="pill" to="/command">
            Boshqaruv markazi
          </Link>
        </nav>
      </div>

      <section className="stat-strip" aria-live="polite" aria-busy={summary.loading && !s}>
        {SEVERITY_ORDER.map((k) => (
          <Stat key={k} label={SEVERITY_META[k].label} color={SEVERITY_META[k].color} value={s ? fmtNumber(s.strip.open[k]) : "—"} sub="hal qilinmagan" />
        ))}
        <Stat label="Kompyuterlar" value={s ? fmtNumber(s.strip.open_devices) : "—"} sub="ochiq xavfi bor" />
        <Stat label="Yangi" value={s ? fmtNumber(s.strip.new_24h) : "—"} sub="oxirgi 24 soatda" />
        <Stat label="Hal qilindi" color="var(--status-good)" value={s ? fmtNumber(s.strip.resolved_7d) : "—"} sub="oxirgi 7 kunda" />
      </section>

      <section className="card toolbar filterbar" aria-label="Filtrlar">
        <div className="chips" role="group" aria-label="Xavf darajasi">
          {SEVERITY_ORDER.map((k) => {
            const on = severities.includes(k);
            return (
              <button
                key={k}
                type="button"
                className={on ? "chip active" : "chip"}
                aria-pressed={on}
                title={SEVERITY_META[k].hint}
                onClick={() => setParam("sev", on ? severities.filter((x) => x !== k) : [...severities, k])}
              >
                {on ? <Ic name="check" size="xs" /> : <i className="sw sw--round" style={{ background: SEVERITY_META[k].color }} />}
                {SEVERITY_META[k].label} <span className="muted num">{sevCount ? fmtNumber(sevCount[k]) : ""}</span>
              </button>
            );
          })}
        </div>
        <label className="select-field">
          <span>Holat</span>
          <select value={status} onChange={(e) => setParam("status", e.target.value === "open" ? "" : e.target.value)}>
            {STATUSES.map((o) => (
              <option key={o.key} value={o.key}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label className="select-field">
          <span>Toifa</span>
          <select value={category} onChange={(e) => setParam("category", e.target.value)}>
            <option value="">Barcha toifalar</option>
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {CATEGORY_LABEL[c]}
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
        <label className="select-field grow">
          <span>Qidiruv</span>
          <input type="search" value={qInput} onChange={(e) => setQInput(e.target.value)} placeholder="Kompyuter yoki maktab nomi" />
        </label>
      </section>

      <div className="grid-2">
        {s?.child_level && !area ? (
          <Card
            title={BY_CHILD[s.child_level]}
            subtitle={
              s.child_level === "region" ? "Tanlangan filtrlar bo'yicha · hududni bosing — faqat o'sha hudud" : "Eng ko'p xavfli 10 tasi · bosing — faqat o'sha"
            }
            loading={summary.loading && !s}
            error={summary.error}
            empty={s.by_child.length === 0}
          >
            {s.child_level === "region" ? (
              <RegionMap
                data={s.by_child.map((c) => ({ code: c.code ?? "", id: String(c.id), name: c.name, value: c.alerts }))}
                format={fmtNumber}
                onSelect={(id) => setParam("area", id)}
              />
            ) : (
              <BarList
                items={s.by_child.slice(0, 10).map((c) => ({ key: String(c.id), label: c.name, value: c.alerts }))}
                format={fmtNumber}
                onSelect={(id) => setParam("area", id)}
              />
            )}
          </Card>
        ) : (
          <Card
            title="Eng ko'p xavf — maktablar"
            subtitle="Tanlangan filtrlar bo'yicha · 5 tasi"
            loading={summary.loading && !s}
            error={summary.error}
            empty={!s?.top_schools.length}
          >
            <TopSchools items={s?.top_schools ?? []} />
          </Card>
        )}
        <Card
          title="Turlari bo'yicha"
          subtitle="Tanlangan filtrlar bo'yicha · eng ko'pi birinchi"
          loading={summary.loading && !s}
          error={summary.error}
          empty={!s?.by_kind.length}
        >
          {s && <AlertKinds items={s.by_kind} />}
        </Card>
      </div>

      <Card
        title="Ogohlantirishlar"
        subtitle={matching !== null ? `${fmtNumber(matching)} ta topildi · ${fmtNumber(rows.length)} tasi ko'rsatilgan` : undefined}
        loading={list.loading && !list.data}
        error={list.error}
        empty={rows.length === 0}
        actions={
          <button
            className="btn-ghost btn-sm"
            disabled={rows.length === 0}
            onClick={() =>
              downloadCsv(
                `xavflar ${isoDay(new Date())}.csv`,
                ["ID", "Daraja", "Xavf", "Toifa", "Kompyuter", "Maktab", "Tuman", "Hudud", "Vaqt", "Holat", "Hal qildi"],
                rows.map((a) => [
                  String(a.id),
                  SEVERITY_META[a.severity].label,
                  ALERT_LABEL[a.kind] ?? a.kind,
                  CATEGORY_LABEL[a.category] ?? a.category,
                  a.hostname,
                  a.school_name,
                  a.district_name,
                  a.region_name,
                  fmtDateTime(a.occurred_at),
                  a.resolved_at ? "Hal qilingan" : "Ochiq",
                  a.resolved_by ?? "",
                ]),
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
                <th>ID</th>
                <th>Daraja</th>
                <th>Xavf</th>
                <th>Joylashuv</th>
                <th>Kompyuter</th>
                <th>Vaqt</th>
                <th>Holat</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((a) => (
                <tr key={a.id} className="is-clickable" tabIndex={0} onClick={() => setChosen(a)} onKeyDown={(k) => k.key === "Enter" && setChosen(a)}>
                  <td className="mono">#{a.id}</td>
                  <td>
                    <SeverityChip severity={a.severity} />
                  </td>
                  <td className="ellipsis-cell">
                    <b>{ALERT_LABEL[a.kind] ?? a.kind}</b>
                    <div className="sub">{CATEGORY_LABEL[a.category] ?? a.category}</div>
                  </td>
                  <td>
                    {a.school_name}
                    <div className="sub">
                      {a.district_name}, {a.region_name}
                    </div>
                  </td>
                  <td>
                    <Link className="mono" to={`/devices/${a.device_id}`} onClick={(ev) => ev.stopPropagation()}>
                      {a.hostname}
                    </Link>
                  </td>
                  <td>
                    {fmtDateTime(a.occurred_at)}
                    <div className="sub">{fmtAgo(a.occurred_at)}</div>
                  </td>
                  <td>
                    {a.resolved_at ? <span className="chip chip--success">Hal qilingan</span> : <span className="chip chip--error">Ochiq</span>}
                    {a.resolved_by && <div className="sub">{a.resolved_by}</div>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {nextCursor && (
          <div className="load-more">
            <button className="btn-ghost" onClick={loadMore} disabled={loadingMore}>
              {loadingMore ? "Yuklanmoqda…" : `Yana ${PAGE} ta yuklash`}
            </button>
          </div>
        )}
      </Card>

      {s?.child_level && !area ? (
        <div className="grid-2">
          {canTrend && <AlertTrend />}
          <Card
            title="Eng ko'p xavf — maktablar"
            subtitle="Tanlangan filtrlar bo'yicha · 5 tasi"
            loading={summary.loading && !s}
            error={summary.error}
            empty={!s.top_schools.length}
          >
            <TopSchools items={s.top_schools} />
          </Card>
        </div>
      ) : (
        canTrend && <AlertTrend />
      )}

      {chosen && (
        <AlertSheet
          a={chosen}
          onClose={() => setChosen(null)}
          onResolve={allowed("alerts.resolve") ? resolve : undefined}
          onOpenSchool={(id) => navigate(`/explore${qs({ level: "school", id })}`)}
        />
      )}
      {toast}
    </>
  );
}

export function SeverityChip({ severity }: { severity: AlertSeverity }) {
  const m = SEVERITY_META[severity];
  return (
    <span className="chip chip--plain" title={m.hint}>
      <i className="sw sw--round" style={{ background: m.color }} />
      {m.label}
    </span>
  );
}

function TopSchools({ items }: { items: AlertSummary["top_schools"] }) {
  return (
    <ul className="toplist">
      {items.map((x) => (
        <li key={x.id}>
          <Link to={`/explore${qs({ level: "school", id: x.id })}`}>
            <span className="toplist__name">
              {x.name}
              <small className="muted">
                {x.district} · {fmtNumber(x.devices)} ta kompyuter
              </small>
            </span>
            <span className="chip chip--error">{fmtNumber(x.alerts)}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** Kunlar bo'yicha dinamika (toifalar kesimida) — tanlangan davrda, sahifa filtrlaridan mustaqil. */
function AlertTrend() {
  const [range, setRange] = useRange("30d");
  const from = isoDay(range.from);
  const to = isoDay(addDays(range.to, -1));
  const trend = useAnalytics({ metrics: ["alerts"], dimensions: ["day", "alert_category"], from, to, limit: 5000 });
  const days = [...new Set((trend.data?.rows ?? []).map((r) => r.dims[0].key))].sort();
  const cell = new Map((trend.data?.rows ?? []).map((r) => [`${r.dims[0].key}|${r.dims[1].key}`, r.values[0] ?? 0]));
  return (
    <Card
      title="Kunlar bo'yicha"
      subtitle="Barcha ogohlantirishlar, toifalar kesimida"
      actions={<RangePicker value={range.key} onChange={setRange} />}
      loading={trend.loading}
      error={trend.error}
      empty={days.length === 0}
      table={
        <table className="table table--dense">
          <thead>
            <tr>
              <th>Kun</th>
              {CATEGORIES.map((c) => (
                <th key={c} className="num">
                  {CATEGORY_LABEL[c]}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {days.map((d) => (
              <tr key={d}>
                <td>{d.split("-").reverse().join(".")}</td>
                {CATEGORIES.map((c) => (
                  <td key={c} className="num">
                    {fmtNumber(cell.get(`${d}|${c}`) ?? 0)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      }
    >
      <Columns
        x={days.map((d) => ({ key: d, label: fmtDayShort(d), title: d.split("-").reverse().join(".") }))}
        series={CATEGORIES.map((c, i) => ({ key: c, label: CATEGORY_LABEL[c], color: SERIES[i], values: days.map((d) => cell.get(`${d}|${c}`) ?? null) }))}
        format={fmtNumber}
        height={220}
      />
    </Card>
  );
}

type HwPart = { kind?: string; vendor?: string; model?: string; serial?: string; slot?: string; capacity_bytes?: number; type?: string };

function partText(p: HwPart | undefined): string {
  if (!p) return "—";
  const name = [p.vendor && !p.model?.startsWith(p.vendor) ? p.vendor : "", p.model].filter(Boolean).join(" ") || "Nomi noma'lum";
  const extra = [p.type, p.capacity_bytes ? fmtBytes(p.capacity_bytes) : "", p.slot].filter(Boolean).join(" · ");
  return extra ? `${name} (${extra})` : name;
}

/** Ogohlantirish tafsiloti: nima bo'ldi, qayerda, va "hal qilindi" tugmasi. */
function AlertSheet({
  a,
  onClose,
  onResolve,
  onOpenSchool,
}: {
  a: AlertItem;
  onClose: () => void;
  onResolve?: (a: AlertItem) => void;
  onOpenSchool: (id: number) => void;
}) {
  const d = a.details ?? {};
  const str = (k: string) => (typeof d[k] === "string" ? (d[k] as string) : "");
  return (
    <Sheet
      title={
        <>
          <span className="mono muted small">#{a.id}</span>
          <br />
          {ALERT_LABEL[a.kind] ?? a.kind}
        </>
      }
      onClose={onClose}
      footer={
        <>
          {!a.resolved_at && onResolve && (
            <button className="btn" onClick={() => onResolve(a)}>
              <Ic name="check" size="xs" /> Hal qilindi
            </button>
          )}
          <Link className="btn-ghost" to={`/devices/${a.device_id}`}>
            Kompyuter kartasi
          </Link>
        </>
      }
    >
      <div className="row row--wrap">
        <SeverityChip severity={a.severity} />
        {a.resolved_at ? <span className="chip chip--success">Hal qilingan</span> : <span className="chip chip--error">Ochiq</span>}
        <span className="chip">{CATEGORY_LABEL[a.category] ?? a.category}</span>
      </div>
      <p className="muted small">{SEVERITY_META[a.severity].hint}.</p>
      <dl className="kv">
        <dt>Aniqlangan</dt>
        <dd>
          {fmtDateTime(a.occurred_at)}
          <div className="sub">{fmtAgo(a.occurred_at)}</div>
        </dd>
        {a.category === "hardware" && (
          <>
            <dt>Komponent</dt>
            <dd>{COMPONENT_LABEL[str("kind")] ?? (str("kind") || "—")}</dd>
            {a.kind !== "added" && (
              <>
                <dt>Oldin</dt>
                <dd>{partText(d.old as HwPart | undefined)}</dd>
              </>
            )}
            {a.kind !== "removed" && (
              <>
                <dt>Hozir</dt>
                <dd>{partText(d.new as HwPart | undefined)}</dd>
              </>
            )}
          </>
        )}
        {a.category === "tamper" && str("detail") && (
          <>
            <dt>Tafsilot</dt>
            <dd className="pre-wrap">{str("detail")}</dd>
          </>
        )}
        {a.category === "update" && (
          <>
            <dt>Versiya</dt>
            <dd className="mono">
              {str("from_version") || "?"} → {str("to_version") || "?"}
            </dd>
            {str("reason") && (
              <>
                <dt>Sabab</dt>
                <dd className="pre-wrap">{str("reason")}</dd>
              </>
            )}
          </>
        )}
        {a.resolved_at && (
          <>
            <dt>Hal qilingan</dt>
            <dd>
              {fmtDateTime(a.resolved_at)}
              {a.resolved_by && <div className="sub">{a.resolved_by}</div>}
            </dd>
          </>
        )}
        <dt>Kompyuter</dt>
        <dd>
          <span className="mono">{a.hostname}</span>
          <div className="row" style={{ marginTop: "0.25rem" }}>
            <StatusBadge status={a.device_status} />
            <span className="muted small">{fmtAgo(a.last_seen_at)}</span>
          </div>
        </dd>
        <dt>Maktab</dt>
        <dd>
          <button className="link-btn" onClick={() => onOpenSchool(a.school_id)}>
            {a.school_name}
          </button>
        </dd>
        <dt>Tuman · hudud</dt>
        <dd>
          {a.district_name}, {a.region_name}
        </dd>
      </dl>
    </Sheet>
  );
}
