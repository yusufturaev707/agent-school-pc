import type { AppSession, Segment, SegmentState } from "../../api/types";
import { appLabel, appMeta } from "../../lib/apps";
import { fmtDuration, fmtTime } from "../../lib/format";
import { AppIcon } from "../AppIcon";
import { Ic, type IconName } from "../Icon";
import { isOnSegment, SEGMENT_META } from "../Status";
import { TipRow, TipTitle, useTip } from "../Tooltip";

const H = 3600 * 1000;

/** Quvvat hodisalari (agent power tracker): nomi, ikonka va rangi. */
export const POWER_META: Record<string, { label: string; icon: IconName; color: string }> = {
  boot: { label: "Yoqildi", icon: "power", color: "var(--status-good)" },
  wake: { label: "Uyqudan uyg'ondi", icon: "sun", color: "#d28e05" },
  sleep: { label: "Uyqu rejimiga o'tdi", icon: "moon", color: "#6a4ce2" },
  shutdown: { label: "O'chirildi", icon: "power", color: "#6e717c" },
  unclean_shutdown: { label: "Kutilmaganda o'chdi (tok uzilishi yoki qotish)", icon: "alert", color: "var(--status-critical)" },
  agent_start: { label: "Agent ishga tushdi", icon: "play", color: "#3949ab" },
  agent_stop: { label: "Agent to'xtadi", icon: "pause", color: "#767680" },
};
export const powerMeta = (kind: string) =>
  POWER_META[kind] ?? {
    label: kind,
    icon: "activity" as IconName,
    color: "#767680",
  };

const STATE_TEXT: Record<SegmentState, string> = {
  on: "Yoniq, server bilan aloqa bor",
  on_no_connection: "Yoniq, lekin server bilan aloqa yo'q",
  off: "O'chiq",
  unknown: "Aloqa uzilgan, yoniq yoki o'chiqligi noma'lum",
};

export interface PowerEvent {
  time: string;
  kind: string;
}

/** Server ko'rgan aloqa o'zgarishi va sababi (Timeline.status_events). */
export interface ConnectionEvent {
  time: string;
  status: string;
  reason: string;
}

/** Ko'rinadigan oraliq: faollik bo'lgan soatlar atrofida (kamida 8 soat) yoki butun kun. */
export function dayWindow(segments: Segment[], dayStart: Date, full: boolean): [number, number] {
  const d0 = dayStart.getTime();
  const d1 = d0 + 24 * H;
  const on = segments.filter(isOnSegment);
  if (full || !on.length) return [d0, d1];
  let a = Math.floor((new Date(on[0].start).getTime() - d0) / H) - 1;
  let b = Math.ceil((new Date(on[on.length - 1].end).getTime() - d0) / H) + 1;
  a = Math.max(0, a);
  b = Math.min(24, b);
  while (b - a < 8) {
    if (b < 24) b++;
    if (b - a < 8 && a > 0) a--;
  }
  return [d0 + a * H, d0 + b * H];
}

/** Ketma-ket bir xil dastur sessiyalarini (orasidagi tanaffus < 90 s) birlashtiradi — chizma yengil bo'lsin. */
function mergeSessions(sessions: AppSession[]): AppSession[] {
  const out: AppSession[] = [];
  for (const s of sessions) {
    const last = out[out.length - 1];
    if (last && last.app_name === s.app_name && new Date(s.start).getTime() - new Date(last.end).getTime() < 90_000) {
      out[out.length - 1] = { ...last, end: s.end, duration_sec: last.duration_sec + s.duration_sec };
    } else out.push({ ...s });
  }
  return out;
}

interface Props {
  segments: Segment[];
  sessions: AppSession[];
  power: PowerEvent[];
  dayStart: Date;
  view: [number, number];
  /** Bugun bo'lsa — "Hozir" chizig'i */
  now?: Date;
}

/**
 * Bir kunlik xronologiya: uch qator — holat (yoniq / aloqasiz / o'chiq), faol dastur va
 * quvvat hodisalari (yoqildi, o'chdi, uyqu ...). Har bir bo'lak ustiga kursor olib borilsa
 * yoki Tab bilan kelinsa — aniq vaqt va davomiylik.
 */
export function DayTimeline({ segments, sessions, power, dayStart, view, now }: Props) {
  const tip = useTip();
  const [v0, v1] = view;
  const span = v1 - v0;
  const pos = (t: number) => Math.min(100, Math.max(0, ((t - v0) / span) * 100));
  const visible = <T extends { start: string; end: string }>(list: T[]) =>
    list.filter((x) => new Date(x.end).getTime() > v0 && new Date(x.start).getTime() < v1);

  const hours = span / H;
  const step = hours <= 12 ? 1 : hours <= 16 ? 2 : 3;
  const ticks: number[] = [];
  for (let t = v0; t <= v1 + 1; t += step * H) ticks.push(t);
  const hourLabel = (t: number) => `${String(Math.round((t - dayStart.getTime()) / H)).padStart(2, "0")}:00`;

  const nowT = now?.getTime();
  const showNow = nowT !== undefined && nowT > v0 && nowT < v1;
  const merged = mergeSessions(visible(sessions));

  const grid = (
    <div className="daytl__grid" aria-hidden="true">
      {ticks.map((t) => (
        <i key={t} style={{ left: `${pos(t)}%` }} />
      ))}
    </div>
  );

  return (
    <div className="table-wrap daytl-wrap">
      <div className="daytl">
        <div className="daytl__row">
          <span />
          <div className="daytl__axis">
            {ticks.map((t, i) => (
              <span
                key={t}
                style={{
                  left: `${pos(t)}%`,
                  transform: i === 0 ? "none" : i === ticks.length - 1 ? "translateX(-100%)" : undefined,
                }}
              >
                {hourLabel(t)}
              </span>
            ))}
          </div>
        </div>

        <div className="daytl__body">
          <div className="stack" style={{ gap: "0.625rem" }}>
            <div className="daytl__row">
              <span className="daytl__label">
                <Ic name="power" size="s" /> Holat
              </span>
              <div className="daytl__track">
                {grid}
                {visible(segments).map((s) => {
                  const a = Math.max(new Date(s.start).getTime(), v0);
                  const b = Math.min(new Date(s.end).getTime(), v1);
                  const w = pos(b) - pos(a);
                  const meta = SEGMENT_META[s.state];
                  return (
                    <span
                      key={s.start}
                      className={`daytl__seg${s.state === "off" || s.state === "unknown" ? " is-off" : s.state === "on_no_connection" ? " is-warn" : ""}`}
                      style={{
                        left: `${pos(a)}%`,
                        width: `${w}%`,
                        background: meta.color,
                      }}
                      {...tip(
                        <>
                          <TipTitle>
                            {fmtTime(s.start)} – {fmtTime(s.end)}
                          </TipTitle>
                          <TipRow value={fmtDuration(s.seconds)} label={STATE_TEXT[s.state]} color={meta.color} />
                        </>,
                      )}
                    >
                      {w > 9 ? `${meta.label} · ${fmtDuration(s.seconds)}` : w > 4 ? fmtDuration(s.seconds) : ""}
                    </span>
                  );
                })}
              </div>
            </div>

            <div className="daytl__row">
              <span className="daytl__label">
                <Ic name="apps" size="s" /> Faol dastur
              </span>
              <div className="daytl__track daytl__track--apps">
                {grid}
                {merged.map((s) => {
                  const a = Math.max(new Date(s.start).getTime(), v0);
                  const b = Math.min(new Date(s.end).getTime(), v1);
                  const w = pos(b) - pos(a);
                  const m = appMeta(s.app_name);
                  return (
                    <span
                      key={s.start}
                      className="daytl__seg"
                      style={{
                        left: `${pos(a)}%`,
                        width: `${w}%`,
                        background: m.color,
                        fontSize: "0.6875rem",
                      }}
                      {...tip(
                        <>
                          <TipTitle>{appLabel(s.app_name)}</TipTitle>
                          <TipRow value={fmtDuration(s.duration_sec)} label={`${fmtTime(s.start)} – ${fmtTime(s.end)}`} color={m.color} />
                        </>,
                      )}
                    >
                      {w > 7 ? appLabel(s.app_name) : ""}
                    </span>
                  );
                })}
              </div>
            </div>

            <div className="daytl__row">
              <span className="daytl__label">
                <Ic name="bell" size="s" /> Hodisalar
              </span>
              <div className="daytl__track daytl__track--events">
                {power
                  .filter((p) => {
                    const t = new Date(p.time).getTime();
                    return t >= v0 && t <= v1;
                  })
                  .map((p, i) => {
                    const m = powerMeta(p.kind);
                    return (
                      <span
                        key={`${p.time}-${i}`}
                        className="daytl__mark"
                        style={{
                          left: `${pos(new Date(p.time).getTime())}%`,
                          background: m.color,
                        }}
                        aria-label={`${fmtTime(p.time)} ${m.label}`}
                        {...tip(<TipRow value={fmtTime(p.time)} label={m.label} color={m.color} />)}
                      >
                        <Ic name={m.icon} size="xs" />
                      </span>
                    );
                  })}
              </div>
            </div>
          </div>
          {showNow && (
            <div
              className="daytl__row"
              style={{
                position: "absolute",
                inset: 0,
                pointerEvents: "none",
                alignItems: "stretch",
              }}
              aria-hidden="true"
            >
              <span />
              <div style={{ position: "relative" }}>
                <i className="daytl__now" style={{ left: `${pos(nowT!)}%` }} />
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------- kun jurnali

interface JournalRow {
  time: string;
  end?: string;
  icon: IconName;
  color: string;
  title: string;
  sub?: string;
  apps?: { name: string; seconds: number }[];
}

/** Bo'lak ichida eng ko'p ishlatilgan dasturlar (ko'pi bilan 4 ta). */
function topAppsIn(sessions: AppSession[], a: number, b: number) {
  const by = new Map<string, number>();
  for (const s of sessions) {
    const sa = Math.max(new Date(s.start).getTime(), a);
    const sb = Math.min(new Date(s.end).getTime(), b);
    if (sb > sa) by.set(s.app_name, (by.get(s.app_name) ?? 0) + (sb - sa) / 1000);
  }
  return [...by.entries()]
    .filter(([, sec]) => sec >= 60)
    .sort((x, y) => y[1] - x[1])
    .slice(0, 4)
    .map(([name, seconds]) => ({ name, seconds }));
}

const NEAR = 3 * 60 * 1000;

/** `at` paytiga eng yaqin (±3 daq) aloqa uzilishining sababi. */
function nearestReason(status: ConnectionEvent[], at: number): string | undefined {
  let best: ConnectionEvent | undefined;
  let bestGap = NEAR;
  for (const e of status) {
    const gap = Math.abs(new Date(e.time).getTime() - at);
    if (e.status !== "online" && gap <= bestGap) [best, bestGap] = [e, gap];
  }
  return best?.reason;
}

/**
 * Kun jurnali — kun qanday o'tganini so'z bilan: "08:02 Yoqildi · 3 soat 38 daq yoniq,
 * asosan Word va Chrome", "11:40 Uyqu rejimiga o'tdi · 25 daq" ...
 * Holat bo'lagining boshiga yaqin (±3 daq) quvvat hodisasi — o'sha bo'lakning sababi sifatida ko'rsatiladi.
 * Hodisa hali kelmagan bo'lsa (kompyuter o'chiq turibdi, agent uni yoqilgach yuboradi) — sababi server
 * ko'rgan aloqa o'zgarishidan olinadi.
 */
export function DayJournal({
  segments,
  sessions,
  power,
  status,
  dayStart,
  now,
}: {
  segments: Segment[];
  sessions: AppSession[];
  power: PowerEvent[];
  status: ConnectionEvent[];
  dayStart: Date;
  now?: Date;
}) {
  const dayFrom = dayStart.getTime();
  const used = new Set<number>();
  const firstOn = segments.findIndex(isOnSegment);
  const rows: JournalRow[] = [];

  segments.forEach((s, i) => {
    // Kun boshidagi o'chiq vaqt jurnalga kirmaydi (u "kechasi o'chiq edi"). Oxirgisi kiradi:
    // aks holda jurnal kunduzgi uyqu bilan tugab, kompyuter hozir ham uxlayotgandek ko'rinadi.
    if (s.state === "off" && (firstOn < 0 || i < firstOn)) return;
    // 1 daqiqadan qisqa bo'laklar (qayta ulanish, agent qayta ishga tushishi) — grafikda bor, jurnalda shovqin
    if (s.seconds < 60 && !(now && i === segments.length - 1)) return;
    const a = new Date(s.start).getTime();
    const b = new Date(s.end).getTime();
    const evIdx = power.findIndex(
      (p, k) => !used.has(k) && Math.abs(new Date(p.time).getTime() - a) <= NEAR && p.kind !== "agent_start" && p.kind !== "agent_stop",
    );
    const ev = evIdx >= 0 ? power[evIdx] : undefined;
    if (evIdx >= 0) used.add(evIdx);
    const ongoing = now && i === segments.length - 1 && now.getTime() - b < NEAR;
    const dur = `${fmtDuration(s.seconds)}${ongoing ? " · hozirgacha" : ""}`;
    if (!isOnSegment(s)) {
      const reason = nearestReason(status, a);
      if (s.state === "unknown") {
        rows.push({
          time: s.start,
          end: s.end,
          icon: "wifiOff",
          color: "var(--status-warning)",
          title: reason === "agent_stop" ? "Agent to'xtadi — aloqa yo'q" : "Aloqa kutilmaganda uzildi",
          sub: `${dur} · yoniq yoki o'chiqligi noma'lum`,
        });
        return;
      }
      const kind = ev?.kind ?? (reason === "sleep" || reason === "shutdown" ? reason : undefined);
      const m = kind
        ? powerMeta(kind)
        : {
            icon: "power" as IconName,
            color: "#9a9aa4",
            label: "O'chiq turdi",
          };
      rows.push({
        time: s.start,
        end: s.end,
        icon: m.icon,
        color: m.color,
        title: m.label,
        sub: `${fmtDuration(s.seconds)} ${kind === "sleep" ? "uyquda" : "o'chiq"}${ongoing ? " · hozirgacha" : ""}`,
      });
    } else {
      const m = SEGMENT_META[s.state];
      rows.push({
        time: s.start,
        end: s.end,
        icon: ev ? powerMeta(ev.kind).icon : s.state === "on" ? "check" : "wifiOff",
        color: m.color,
        title: ev
          ? `${powerMeta(ev.kind).label} — ${STATE_TEXT[s.state].toLowerCase()}`
          : i === firstOn && i === 0 && a <= dayFrom
            ? `Oldingi kundan beri yoniq — ${STATE_TEXT[s.state].toLowerCase()}`
            : STATE_TEXT[s.state],
        sub: `${fmtTime(s.start)} – ${ongoing ? "hozir" : fmtTime(s.end)} · ${dur}`,
        apps: topAppsIn(sessions, a, b),
      });
    }
  });
  // Bo'lakka bog'lanmagan hodisalar (masalan, kutilmagan o'chish, agent qayta ishga tushishi) — alohida qator
  power.forEach((p, k) => {
    if (used.has(k)) return;
    const m = powerMeta(p.kind);
    rows.push({ time: p.time, icon: m.icon, color: m.color, title: m.label });
  });
  rows.sort((x, y) => new Date(x.time).getTime() - new Date(y.time).getTime());

  if (!rows.length) return <p className="muted empty">Bu kunda kompyuter yoqilmagan.</p>;
  return (
    <ol className="journal">
      {rows.map((r, i) => (
        <li key={`${r.time}-${i}`}>
          <span className="journal__t">{fmtTime(r.time)}</span>
          <span className="journal__rail">
            <span className="journal__dot" style={{ background: r.color }}>
              <Ic name={r.icon} size="xs" />
            </span>
          </span>
          <div className="journal__body">
            <span className="journal__title">{r.title}</span>
            {r.sub && <div className="sub">{r.sub}</div>}
            {r.apps && r.apps.length > 0 && (
              <div className="journal__apps">
                {r.apps.map((a) => (
                  <span key={a.name}>
                    <AppIcon name={a.name} size="s" category={false} />
                    {appLabel(a.name)} · {fmtDuration(a.seconds)}
                  </span>
                ))}
              </div>
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}
