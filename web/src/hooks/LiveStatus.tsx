import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { tokenStore } from "../api/client";
import type { DeviceStatus, LiveEvent } from "../api/types";

/**
 * Jonli holat: server /ws/dashboard orqali "kompyuter X online/offline bo'ldi" va
 * "yangi ogohlantirish" xabarlarini yuboradi (faqat foydalanuvchi doirasidagilarini).
 *
 * Ulanish: token URL'da emas, birinchi xabarda yuboriladi — proxy loglariga tushmaydi.
 *
 * - `overrides` — oxirgi kelgan holatlar (ro'yxatdagi kompyuterlar darhol yangilanadi)
 * - `reasons`   — shu holatlarning sababi (masalan offline + "sleep" — uyqu rejimida)
 * - `version`   — har yangi xabarda oshadi (statistikani qayta yuklash uchun signal)
 * - `events`    — oxirgi 50 ta xabar (yangisi birinchi) — "jonli lenta" uchun
 */
interface LiveState {
  connected: boolean;
  version: number;
  overrides: ReadonlyMap<string, DeviceStatus>;
  reasons: ReadonlyMap<string, string>;
  events: readonly LiveEvent[];
}

const MAX_EVENTS = 50;
const EMPTY: LiveState = { connected: false, version: 0, overrides: new Map(), reasons: new Map(), events: [] };
const LiveContext = createContext<LiveState>(EMPTY);

export function LiveStatusProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<LiveState>(EMPTY);
  const overrides = useRef(new Map<string, DeviceStatus>());
  const reasons = useRef(new Map<string, string>());

  useEffect(() => {
    let ws: WebSocket | null = null;
    let retry = 0;
    let timer: number | undefined;
    let stopped = false;

    const connect = () => {
      const token = tokenStore.get();
      if (!token || stopped) return;
      const proto = location.protocol === "https:" ? "wss" : "ws";
      const socket = new WebSocket(`${proto}://${location.host}/ws/dashboard`);
      ws = socket;

      socket.onopen = () => socket.send(JSON.stringify({ type: "auth", token }));
      socket.onmessage = (msg) => {
        const ev = JSON.parse(msg.data) as LiveEvent | { type: "auth_ok" };
        if (ev.type === "auth_ok") {
          retry = 0;
          setState((s) => ({ ...s, connected: true }));
          return;
        }
        if (ev.type === "status") {
          overrides.current.set(ev.device_id, ev.status);
          reasons.current.set(ev.device_id, ev.reason);
          if (overrides.current.size > 5000) {
            overrides.current.clear(); // xotira cheksiz o'smasin
            reasons.current.clear();
          }
        }
        // status ham, alert ham — statistikani yangilash uchun signal
        setState((s) => ({
          connected: true,
          version: s.version + 1,
          overrides: new Map(overrides.current),
          reasons: new Map(reasons.current),
          events: [ev, ...s.events].slice(0, MAX_EVENTS),
        }));
      };
      socket.onclose = () => {
        setState((s) => ({ ...s, connected: false }));
        if (stopped) return;
        // Qayta ulanish: 1s, 2s, 4s ... maksimal 30s
        timer = window.setTimeout(connect, Math.min(30_000, 1000 * 2 ** retry++));
      };
    };

    connect();
    // Ba'zi proxy'lar jim ulanishni uzadi — har 25 soniyada ping
    const ping = window.setInterval(() => ws?.readyState === WebSocket.OPEN && ws.send("ping"), 25_000);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      window.clearInterval(ping);
      ws?.close();
    };
  }, []);

  return <LiveContext.Provider value={state}>{children}</LiveContext.Provider>;
}

export const useLiveStatus = () => useContext(LiveContext);

/**
 * Jonli xabarlar kelganda `reload`ni chaqiradi, lekin ko'pi bilan `intervalMs` da bir marta
 * (minglab kompyuter bir vaqtda yoqilganda serverni so'rovlar bilan bosmaslik uchun).
 */
export function useReloadOnLive(reload: () => void, intervalMs = 15_000) {
  const { version } = useLiveStatus();
  const last = useRef(0);
  useEffect(() => {
    if (version === 0) return;
    const wait = Math.max(0, last.current + intervalMs - Date.now());
    const t = window.setTimeout(() => {
      last.current = Date.now();
      reload();
    }, wait);
    return () => window.clearTimeout(t);
  }, [version, reload, intervalMs]);
}
