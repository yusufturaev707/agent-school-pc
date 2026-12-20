import { useCallback, useMemo, useState, type CSSProperties } from "react";
import { Link } from "react-router-dom";
import { qs } from "../api/client";
import type { CommandCenter, CommandNode, EventItem, Level } from "../api/types";
import { Card } from "../components/Card";
import { Ic, type IconName } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Segmented } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { fmtDateTime, fmtNumber, fmtPercent, fmtTime } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL } from "../lib/labels";
import { REASON_LABEL } from "../lib/events";

// Bola daraja nomlari: respublika ichida — hududlar, viloyat ichida — tumanlar, tuman ichida — maktablar
const CHILD: Record<Level, { many: string; one: string }> = {
  republic: { many: "Respublika", one: "respublika" },
  region: { many: "Hududlar", one: "hudud" },
  district: { many: "Tumanlar", one: "tuman" },
  school: { many: "Maktablar", one: "maktab" },
};
const AVG_LABEL: Record<Level, string> = { republic: "Respublika", region: "Viloyat", district: "Tuman", school: "Maktab" };

/** Onlayn ulushi darajalari: rang hech qachon yolg'iz emas — foiz yozuvi yonida turadi */
const LEVELS = [
  { min: 85, label: "85%+", color: "var(--status-good)" },
  { min: 70, label: "70–84%", color: "var(--status-warning)" },
  { min: 60, label: "60–69%", color: "var(--status-serious)" },
  { min: 0, label: "60% dan past", color: "var(--status-critical)" },
];
const levelColor = (pct: number) => LEVELS.find((l) => pct >= l.min)!.color;

const INSIGHT_ICON: Record<string, IconName> = { trend: "trend", wifiOff: "wifiOff", alert: "alert", shield: "shield", monitor: "monitor", upload: "upload" };

const pct = (n: CommandNode) => (n.total ? (n.online / n.total) * 100 : 0);
const round1 = (v: number) => Math.round(v * 10) / 10;

type SortKey = "best" | "worst" | "name";

/**
 * Boshqaruv markazi: rahbar uchun bir qarashda — oddiy tildagi xulosalar (server qoidalari bo'yicha
 * haqiqiy sonlardan), hozir ishlayotganlar halqasi, bola tugunlar reytingi va tanlanganining tafsiloti,
 * xavfsizlik indeksi, hal qilinmagan ogohlantirishlar va jonli agent oqimi.
 */
export function CommandPage() {
  const [nonce, setNonce] = useState(0);
  const bump = useCallback(() => setNonce((n) => n + 1), []);
  useReloadOnLive(bump, 15_000);

  const cc = useApi<CommandCenter>(`/api/stats/command${qs({ _: nonce })}`, { refreshMs: 30_000 });
  const stream = useApi<{ items: EventItem[] }>(`/api/events${qs({ limit: 14, _: nonce })}`, { refreshMs: 15_000 });

  usePageMeta({ title: "Boshqaruv markazi" });

  const data = cc.data;
  const t = data?.totals;
  const lvl = data?.level ?? "republic";
  const child = data?.child_level || null;

  return (
    <>
      <div className="page-head">
        <p>
          Rahbar uchun bir qarashda: asosiy xulosalar, {child ? `${CHILD[child].many.toLowerCase()} holati` : "kompyuterlar holati"} va xavfsizlik.
          {data && <span className="muted"> {fmtTime(data.generated_at)} holatiga.</span>}
        </p>
        <nav className="pills" aria-label="Bog'liq bo'limlar">
          <span className="pill is-selected" aria-current="page">
            Umumiy
          </span>
          <Link className="pill" to="/explore">
            {child ? CHILD[child].many : "Tuzilma"}
          </Link>
          <Link className="pill" to="/alerts">
            Ogohlantirishlar
          </Link>
          <Link className="pill" to="/devices">
            Kompyuterlar
          </Link>
          <button className="icon-btn" onClick={bump} aria-label="Yangilash" title="Hozir yangilash">
            <Ic name="refresh" />
          </button>
        </nav>
      </div>

      {/* ---------------- Xulosalar ---------------- */}
      {cc.error && !data ? (
        <Card title="Bugungi asosiy xulosalar" error={cc.error}>{null}</Card>
      ) : (
        <div className="cq">
          <section className="insights" aria-label="Bugungi asosiy xulosalar" aria-busy={cc.loading && !data}>
          {!data && [0, 1, 2].map((i) => <div key={i} className="insight is-loading" />)}
          {data?.insights.length === 0 && <div className="insight tone-neutral">Ma'lumot hali mavjud emas — doirada kompyuter yo'q.</div>}
          {data?.insights.map((i, k) => {
            const body = (
              <>
                <span className="insight__ic">
                  <Ic name={INSIGHT_ICON[i.icon] ?? "sparkles"} />
                </span>
                <span>
                  <b className="insight__title">{i.title}</b>
                  <span className="insight__text">{i.text}</span>
                </span>
              </>
            );
            return i.link ? (
              <Link key={k} to={i.link} className={`insight tone-${i.tone}`}>
                {body}
              </Link>
            ) : (
              <div key={k} className={`insight tone-${i.tone}`}>
                {body}
              </div>
            );
          })}
          </section>
        </div>
      )}

      {/* ---------------- Halqa + reyting + tafsilot ---------------- */}
      <div className="flex-wrap">
        <div className="grow-1" style={{ "--basis": "18rem" } as CSSProperties}>
          <Card title="Hozir ishlayapti" subtitle="Serverga ulangan kompyuterlar" loading={cc.loading && !t} error={cc.error} empty={t?.total === 0}>
            {t && <BigRing node={t} />}
          </Card>
        </div>
        {child && data && (
          <div className="grow-2" style={{ "--basis": "42rem" } as CSSProperties}>
            <Ranking data={data} child={child} avgLabel={AVG_LABEL[lvl]} />
          </div>
        )}
      </div>

      {/* ---------------- Xavfsizlik, ogohlantirishlar, oqim ---------------- */}
      <div className="cq">
      <div className="cmd-bottom">
        <Card
          title="Xavfsizlik indeksi"
          subtitle="Quyidagi tekshiruvlardan o'tgan kompyuterlar ulushining o'rtachasi"
          loading={cc.loading && !data}
          error={cc.error}
          empty={data?.security.score == null}
        >
          {data?.security.score != null && <Security score={data.security.score} checks={data.security.checks} />}
        </Card>

        <Card
          title="Hal qilinmagan ogohlantirishlar"
          subtitle="Turi bo'yicha · eng ko'pi birinchi"
          loading={cc.loading && !data}
          error={cc.error}
          empty={data?.open_alerts.length === 0}
          actions={
            <Link className="text-btn" to="/alerts">
              Barchasi
            </Link>
          }
        >
          {data && data.open_alerts.length > 0 && (
            <>
              <p className="big-count">
                <b>{fmtNumber(data.totals.open_alerts)}</b> ta ochiq
              </p>
              <ul className="alert-kinds">
                {data.open_alerts.map((a) => {
                  const max = data.open_alerts[0].alerts || 1;
                  return (
                    <li key={a.category + a.kind}>
                      <span className={`alert-kinds__ic cat-${a.category}`}>
                        <Ic name={a.category === "hardware" ? "cpu" : a.category === "update" ? "upload" : "shield"} size="xs" />
                      </span>
                      <span className="alert-kinds__body">
                        <span className="row row--between">
                          <span className="alert-kinds__name" title={CATEGORY_LABEL[a.category] ?? a.category}>
                            {ALERT_LABEL[a.kind] ?? a.kind}
                          </span>
                          <b className="num">{fmtNumber(a.alerts)}</b>
                        </span>
                        <span className="meter">
                          <span style={{ width: `${(a.alerts / max) * 100}%`, background: "var(--status-critical)" }} />
                        </span>
                        <small className="muted">{fmtNumber(a.devices)} ta kompyuterda</small>
                      </span>
                    </li>
                  );
                })}
              </ul>
            </>
          )}
        </Card>

        <Card title="Agent oqimi" subtitle="Eng so'nggi hodisalar · jonli" loading={stream.loading && !stream.data} error={stream.error} empty={stream.data?.items.length === 0}>
          <div className="terminal" role="log" aria-live="off" aria-label="Agent hodisalari">
            {stream.data?.items.map((e, i) => {
              const tag = termTag(e);
              return (
                <div key={`${e.time}-${e.device_id}-${i}`} className="terminal__line" title={fmtDateTime(e.time)}>
                  <span className="terminal__t">{new Date(e.time).toLocaleTimeString("uz-UZ", { hour12: false })}</span> <span className={`terminal__tag t-${tag}`}>[{tag}]</span>{" "}
                  <span className="terminal__msg">
                    {e.region_name.replace(/ viloyati$/, "")}/{e.school_name}/<Link to={`/devices/${e.device_id}`}>{e.hostname}</Link> {termText(e)}
                  </span>
                </div>
              );
            })}
          </div>
        </Card>
      </div>
      </div>
    </>
  );
}

/** Terminal yorlig'i: holat / ogohlantirish / agent logi */
function termTag(e: EventItem): string {
  if (e.type === "status") return e.kind === "online" ? "OK" : e.kind === "offline" ? "OFF" : "WARN";
  if (e.type === "alert") return e.level === "error" ? "ALERT" : "WARN";
  return e.level === "error" ? "ERR" : "WARN";
}
function termText(e: EventItem): string {
  if (e.type === "status") {
    const s = e.kind === "online" ? "onlayn" : e.kind === "offline" ? "o'chirildi" : "aloqa uzildi";
    const r = REASON_LABEL[e.message ?? ""];
    return r ? `${s} (${r})` : s;
  }
  if (e.type === "alert") return ALERT_LABEL[e.kind] ?? e.kind;
  return e.message || "agent xatosi";
}

/** Katta halqa: onlayn (yashil) + aloqa yo'q (sariq) jami ichida; markazda onlayn ulushi. */
function BigRing({ node: t }: { node: CommandNode }) {
  const R = 100;
  const C = 2 * Math.PI * R;
  const on = t.total ? t.online / t.total : 0;
  const nc = t.total ? t.no_connection / t.total : 0;
  const gap = t.online && t.no_connection ? 4 : 0; // segmentlar orasida sirt rangidagi bo'shliq
  const p = round1(on * 100);
  return (
    <div className="bigring">
      <svg viewBox="0 0 240 240" role="img" aria-label={`Kompyuterlarning ${fmtPercent(p)} onlayn: ${t.online} / ${t.total}`}>
        <circle cx="120" cy="120" r={R} fill="none" stroke="var(--surface-2)" strokeWidth="20" />
        {on > 0 && (
          <circle cx="120" cy="120" r={R} fill="none" stroke="var(--status-good)" strokeWidth="20" strokeLinecap="butt" strokeDasharray={`${Math.max(on * C - gap, 0)} ${C}`} transform="rotate(-90 120 120)">
            <title>Onlayn: {fmtNumber(t.online)}</title>
          </circle>
        )}
        {nc > 0 && (
          <circle cx="120" cy="120" r={R} fill="none" stroke="var(--status-warning)" strokeWidth="20" strokeDasharray={`${Math.max(nc * C - gap, 0)} ${C}`} strokeDashoffset={-on * C} transform="rotate(-90 120 120)">
            <title>Yoniq, aloqa yo'q: {fmtNumber(t.no_connection)}</title>
          </circle>
        )}
        <text x="120" y="118" textAnchor="middle" className="bigring__v">
          {fmtPercent(p)}
        </text>
        <text x="120" y="146" textAnchor="middle" className="bigring__s">
          {fmtNumber(t.online)} ta kompyuter
        </text>
        <text x="120" y="166" textAnchor="middle" className="bigring__k">
          jami {fmtNumber(t.total)} dan
        </text>
      </svg>
      <div className="bigring__stats">
        <RingStat color="var(--status-good)" value={t.online} label="Onlayn" />
        <RingStat color="var(--status-warning)" value={t.no_connection} label="Aloqa yo'q" title="Kompyuter yoniq, lekin serverga signal yubormayapti" />
        <RingStat color="var(--surface-2)" value={t.offline} label="O'chiq" />
      </div>
    </div>
  );
}

function RingStat({ color, value, label, title }: { color: string; value: number; label: string; title?: string }) {
  return (
    <div className="tile tile--flat" title={title}>
      <span className="tile-value" style={{ fontSize: "1.25rem" }}>
        {fmtNumber(value)}
      </span>
      <span className="tile-note">
        <i className="legend-key" style={{ background: color, verticalAlign: "-1px", marginRight: 4 }} />
        {label}
      </span>
    </div>
  );
}

/** Bola tugunlar reytingi (onlayn ulushi bo'yicha) + tanlanganining tafsiloti. */
function Ranking({ data, child, avgLabel }: { data: CommandCenter; child: Level; avgLabel: string }) {
  const [sort, setSort] = useState<SortKey>("best");
  const withPcs = useMemo(() => data.children.filter((c) => c.total > 0).sort((a, b) => pct(b) - pct(a) || b.total - a.total), [data.children]);
  const rankOf = useMemo(() => new Map(withPcs.map((c, i) => [c.id, i + 1])), [withPcs]);
  const empty = data.children.filter((c) => c.total === 0);
  // Boshlang'ich tanlov — eng past ulushli (e'tibor kerak bo'lgan) bola
  const [selected, setSelected] = useState<number | null>(null);
  const sel = data.children.find((c) => c.id === selected) ?? withPcs[withPcs.length - 1] ?? data.children[0];

  const ordered =
    sort === "name"
      ? [...data.children].sort((a, b) => a.name.localeCompare(b.name, "uz"))
      : sort === "worst"
        ? [...withPcs].reverse().concat(empty)
        : withPcs.concat(empty);
  const avg = round1(pct(data.totals));
  const noun = CHILD[child];

  return (
    <div className="flex-wrap" style={{ height: "100%" }}>
      <div className="grow-2" style={{ "--basis": "24rem" } as CSSProperties}>
        <Card title={`${noun.many} reytingi`} subtitle={`Onlayn kompyuterlar ulushi · ${noun.one}ni bosing — tafsilot chiqadi`}>
          <ul className="legend">
            {LEVELS.map((l) => (
              <li key={l.label}>
                <span className="legend-key" style={{ background: l.color }} /> {l.label}
              </li>
            ))}
          </ul>
          <div className="row row--between row--wrap" style={{ gap: 8, marginBottom: 8 }}>
            <Segmented
              small
              label="Saralash"
              value={sort}
              onChange={setSort}
              options={[
                { key: "best", label: "Eng yaxshi" },
                { key: "worst", label: "Eng past" },
                { key: "name", label: "Alifbo" },
              ]}
            />
            <span className="muted small">
              {fmtNumber(data.children.length)} ta {noun.one} · {avgLabel.toLowerCase()} o'rtachasi <b>{fmtPercent(avg)}</b>
            </span>
          </div>
          <ol className="rank rank--scroll">
            {ordered.map((c) => {
              const p = round1(pct(c));
              return (
                <li key={c.id}>
                  <button className={c.id === sel?.id ? "rank__row rank__row--sub is-selected" : "rank__row rank__row--sub"} aria-pressed={c.id === sel?.id} onClick={() => setSelected(c.id)}>
                    <span className="rank__n">{rankOf.get(c.id) ?? "—"}</span>
                    <span className="rank__name">
                      {c.name}
                      <small>
                        {fmtNumber(c.schools)} maktab · {fmtNumber(c.total)} PC
                      </small>
                    </span>
                    <span className="rank__bar">{c.total > 0 && <span style={{ width: `${p}%`, background: levelColor(p) }} />}</span>
                    <b className="rank__v">{c.total > 0 ? fmtPercent(p) : "—"}</b>
                  </button>
                </li>
              );
            })}
          </ol>
        </Card>
      </div>
      <div className="grow-1" style={{ "--basis": "17rem" } as CSSProperties}>
        {sel && <Detail node={sel} child={child} rank={rankOf.get(sel.id)} ranked={withPcs.length} avg={avg} avgLabel={avgLabel} />}
      </div>
    </div>
  );
}

/** Asosiy muammo — qat'iy qoida: aloqasizlar ≥15% → o'chiqlar ≥30% → ochiq ogohlantirish → agentsiz maktablar. */
function mainIssue(n: CommandNode): { text: string; tone: "warning" | "error" | "success" | "neutral" } {
  if (n.total === 0) return { text: "Hali kompyuter ulanmagan", tone: "neutral" };
  if (n.no_connection / n.total >= 0.15) return { text: `${fmtNumber(n.no_connection)} ta kompyuter yoniq, lekin aloqa yo'q`, tone: "warning" };
  if (n.offline / n.total >= 0.3) return { text: `${fmtNumber(n.offline)} ta kompyuter o'chiq`, tone: "warning" };
  if (n.open_alerts > 0) return { text: `${fmtNumber(n.open_alerts)} ta hal qilinmagan ogohlantirish`, tone: "error" };
  if (n.schools_covered < n.schools) return { text: `${fmtNumber(n.schools - n.schools_covered)} ta maktabda agent o'rnatilmagan`, tone: "warning" };
  return { text: "Jiddiy muammo yo'q", tone: "success" };
}

function Detail({ node: n, child, rank, ranked, avg, avgLabel }: { node: CommandNode; child: Level; rank?: number; ranked: number; avg: number; avgLabel: string }) {
  const p = round1(pct(n));
  const issue = mainIssue(n);
  const link = child === "school" ? `/devices${qs({ level: "school", id: n.id })}` : `/explore${qs({ level: child, id: n.id })}`;
  // Kecha 5 tadan kam yoqilgan bo'lsa foiz shovqin bo'ladi (backenddagi minDevices bilan bir xil).
  const delta = n.active_yesterday >= 5 ? Math.round(((n.active_today - n.active_yesterday) / n.active_yesterday) * 100) : null;
  return (
    <section className="card detail" aria-live="polite" aria-label={`Tanlangan ${CHILD[child].one}`}>
      <div className="label" style={{ color: "var(--primary)" }}>
        Tanlangan {CHILD[child].one}
      </div>
      <div>
        <h3 className="detail__name">{n.name}</h3>
        <div className="muted small">
          {fmtNumber(n.schools)} ta maktab{n.schools_covered < n.schools && ` (${fmtNumber(n.schools_covered)} tasida agent)`} · {fmtNumber(n.total)} ta kompyuter
        </div>
      </div>
      <div>
        <div className="row row--between muted small">
          <span>Onlayn ulush</span>
          <b style={{ color: "var(--on-surface)", fontSize: "1.125rem" }}>{n.total ? fmtPercent(p) : "—"}</b>
        </div>
        <div className="meter meter--l" style={{ marginTop: 8 }}>
          {n.total > 0 && <span style={{ width: `${p}%`, background: levelColor(p) }} />}
        </div>
        <div className="row row--between muted" style={{ fontSize: "0.75rem", marginTop: 6 }}>
          <span>
            {avgLabel} o'rtachasi: {fmtPercent(avg)}
          </span>
          <span>{rank ? `Reytingda ${rank}-o'rin / ${ranked}` : "Reytingda yo'q"}</span>
        </div>
      </div>
      <div className="tiles tiles--2">
        <div className="tile tile--flat">
          <span className="tile-label">Onlayn</span>
          <span className="tile-value">{fmtNumber(n.online)}</span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Ogohlantirish</span>
          <span className="tile-value" style={n.open_alerts ? { color: "var(--error)" } : undefined}>
            {fmtNumber(n.open_alerts)}
          </span>
        </div>
        <div className="tile tile--flat">
          <span className="tile-label">Aloqa yo'q</span>
          <span className="tile-value">{fmtNumber(n.no_connection)}</span>
        </div>
        <div className="tile tile--flat" title="Bugun kamida bir marta yoqilgan kompyuterlar; kechagi shu vaqt bilan solishtiriladi">
          <span className="tile-label">Bugun faol</span>
          <span className="tile-value">{fmtNumber(n.active_today)}</span>
          {delta !== null && (
            <span className="tile-note">
              {delta >= 0 ? "+" : "−"}
              {Math.abs(delta)}% kechaga nisbatan
            </span>
          )}
        </div>
      </div>
      <div className={`tile tone-${issue.tone}`}>
        <span className="tile-label" style={{ color: "inherit" }}>
          Asosiy muammo
        </span>
        <b>{issue.text}</b>
      </div>
      <Link to={link} className="btn detail__go">
        {child === "school" ? "Maktab kompyuterlarini ko'rish" : `${CHILD[child].one[0].toUpperCase()}${CHILD[child].one.slice(1)} ichiga kirish`} <Ic name="chevron" size="xs" />
      </Link>
    </section>
  );
}

/** Xavfsizlik indeksi: 20 bo'lakli shkala va tekshiruvlar ro'yxati (80% dan pasti — ogohlantirish rangida). */
function Security({ score, checks }: { score: number; checks: CommandCenter["security"]["checks"] }) {
  const color = score >= 85 ? "var(--status-good)" : score >= 70 ? "var(--status-warning)" : "var(--status-critical)";
  const filled = Math.round(score / 5);
  return (
    <div className="security">
      <div className="row" style={{ alignItems: "baseline", gap: 8 }}>
        <span className="security__score" style={{ color }}>
          {score}
        </span>
        <span className="muted">/ 100</span>
      </div>
      <div className="segs" aria-hidden="true">
        {Array.from({ length: 20 }, (_, i) => (
          <span key={i} style={{ background: i < filled ? color : "var(--surface-2)" }} />
        ))}
      </div>
      <dl className="kv kv--compact">
        {checks
          .filter((c) => c.total > 0)
          .map((c) => {
            const v = round1((c.ok / c.total) * 100);
            return (
              <div key={c.key} className="kv__row" title={c.hint}>
                <dt>{c.label}</dt>
                <dd style={v < 80 ? { color: "var(--warning)" } : undefined}>
                  {fmtPercent(v)}
                  {c.ok < c.total && <small className="muted"> · {fmtNumber(c.total - c.ok)} tasi mos emas</small>}
                </dd>
              </div>
            );
          })}
      </dl>
    </div>
  );
}
