import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api/client";
import type { Device, LiveEvent } from "../api/types";
import { useLiveStatus } from "../hooks/LiveStatus";
import { fmtTime } from "../lib/format";
import { ALERT_LABEL, CATEGORY_LABEL } from "../lib/labels";
import { Ic, type IconName } from "./Icon";

// Kompyuter nomlari keshi: lentadagi har xabar uchun qayta so'ramaslik
const names = new Map<string, Promise<string>>();
function hostname(id: string): Promise<string> {
  let p = names.get(id);
  if (!p) {
    p = api<Device>(`/api/devices/${id}`)
      .then((d) => d.hostname)
      .catch(() => id.slice(0, 8));
    names.set(id, p);
  }
  return p;
}

function describe(ev: LiveEvent): { title: string; icon: IconName; tone: string } {
  if (ev.type === "alert") {
    return { title: ALERT_LABEL[ev.kind] ?? CATEGORY_LABEL[ev.category] ?? ev.kind, icon: "alert", tone: "tone-error" };
  }
  if (ev.status === "online") return { title: "Onlayn bo'ldi", icon: "wifi", tone: "tone-success" };
  if (ev.status === "offline") return { title: "O'chirildi", icon: "power", tone: "tone-neutral" };
  return { title: "Aloqa uzildi", icon: "wifiOff", tone: "tone-warning" };
}

/** Jonli lenta: /ws/dashboard orqali kelgan oxirgi hodisalar (sahifa ochiq bo'lgan vaqtdan beri). */
export function LiveFeed({ limit = 12 }: { limit?: number }) {
  const { events, connected } = useLiveStatus();
  const shown = events.slice(0, limit);
  const [resolved, setResolved] = useState<Record<string, string>>({});

  useEffect(() => {
    let alive = true;
    shown.forEach((ev) => {
      if (resolved[ev.device_id]) return;
      hostname(ev.device_id).then((h) => alive && setResolved((r) => (r[ev.device_id] ? r : { ...r, [ev.device_id]: h })));
    });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [events]);

  if (shown.length === 0) {
    return (
      <p className="empty">
        {connected ? "Hozircha yangi hodisa yo'q. Kompyuter yoqilsa, o'chsa yoki ogohlantirish kelsa — shu yerda darhol ko'rinadi." : "Jonli aloqa o'rnatilmoqda…"}
      </p>
    );
  }
  return (
    <div className="feed" aria-live="polite">
      {shown.map((ev, i) => {
        const d = describe(ev);
        return (
          <div key={`${ev.ts}-${ev.device_id}-${i}`} className={i === 0 ? "feed__item is-new" : "feed__item"}>
            <span className={`feed__icon ${d.tone}`}>
              <Ic name={d.icon} size="xs" />
            </span>
            <div className="feed__body">
              <div className="feed__title">
                <Link to={`/devices/${ev.device_id}`}>{resolved[ev.device_id] ?? "…"}</Link> — {d.title}
              </div>
              <div className="feed__time">{fmtTime(ev.ts)}</div>
            </div>
          </div>
        );
      })}
    </div>
  );
}
