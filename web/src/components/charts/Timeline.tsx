import type { Segment } from "../../api/types";
import { fmtDateTime, fmtDayShort, fmtDuration, fmtTime } from "../../lib/format";
import { addDays, eachDay } from "../../lib/range";
import { Legend, SEGMENT_META } from "../Status";
import { TipRow, useTip } from "../Tooltip";

const DAY_MS = 24 * 3600 * 1000;
const HOURS = [0, 6, 12, 18, 24];

/**
 * Kompyuterning "kun xaritasi": har kun — bitta qator (00:00 → 24:00),
 * ichida yoniq / yoniq-aloqasiz / o'chiq / noma'lum bo'laklar. Kursorni bo'lak ustiga
 * olib borsangiz — aniq vaqt oralig'i va davomiyligi ko'rinadi.
 */
export function Timeline({ segments, from, to }: { segments: Segment[]; from: Date; to: Date }) {
  const tip = useTip();
  const days = eachDay(from, to);

  return (
    <div className="timeline">
      <Legend items={Object.values(SEGMENT_META)} />
      <div className="tl-axis">
        <span />
        <div className="tl-hours">
          {HOURS.map((h) => (
            <span key={h} style={{ left: `${(h / 24) * 100}%` }}>
              {String(h).padStart(2, "0")}:00
            </span>
          ))}
        </div>
      </div>
      {days.map((day) => {
        const dayStart = day.getTime();
        const dayEnd = addDays(day, 1).getTime();
        const parts = segments
          .map((s) => ({ s, a: Math.max(new Date(s.start).getTime(), dayStart), b: Math.min(new Date(s.end).getTime(), dayEnd) }))
          .filter((p) => p.b > p.a);
        return (
          <div key={dayStart} className="tl-row">
            <span className="tl-day">{fmtDayShort(day.toISOString())}</span>
            <div className="tl-track">
              {parts.map(({ s, a, b }) => {
                const meta = SEGMENT_META[s.state];
                return (
                  <span
                    key={`${s.start}-${a}`}
                    className="tl-seg"
                    style={{ left: `${((a - dayStart) / DAY_MS) * 100}%`, width: `${((b - a) / DAY_MS) * 100}%`, background: meta.color }}
                    {...tip(
                      <TipRow
                        value={fmtDuration(s.seconds)}
                        label={`${meta.label}: ${fmtTime(s.start)} – ${fmtTime(s.end)}`}
                        color={meta.color}
                      />,
                    )}
                  />
                );
              })}
            </div>
          </div>
        );
      })}
    </div>
  );
}

/** Timeline'ning jadval ko'rinishi (tooltip'siz ham hamma qiymat o'qiladi). */
export function TimelineTable({ segments }: { segments: Segment[] }) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th>Holat</th>
          <th>Boshlanish</th>
          <th>Tugash</th>
          <th className="num">Davomiylik</th>
        </tr>
      </thead>
      <tbody>
        {segments.map((s) => (
          <tr key={s.start}>
            <td>{SEGMENT_META[s.state].label}</td>
            <td>{fmtDateTime(s.start)}</td>
            <td>{fmtDateTime(s.end)}</td>
            <td className="num">{fmtDuration(s.seconds)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
