import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { tokenStore } from "../api/client";
import type { DeviceStatus, StatusEvent } from "../api/types";

/**
 * Jonli holat: backend WebSocket orqali "kompyuter X online/offline bo'ldi" xabarlarini yuboradi.
 *
 * - `overrides` — oxirgi kelgan holatlar (ro'yxatdagi kompyuterlar darhol yangilanadi)
 * - `version`   — har yangi xabarda oshadi (statistikani qayta yuklash uchun signal)
 */
interface LiveState {
  connected: boolean;
  version: number;
  overrides: ReadonlyMap<string, DeviceStatus>;
}

const LiveContext = createContext<LiveState>({ connected: false, version: 0, overrides: new Map() });

export function LiveStatusProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<LiveState>({ connected: false, version: 0, overrides: new Map() });
  const overrides = useRef(new Map<string, DeviceStatus>());

  useEffect(() => {
    let ws: WebSocket | null = null;
    let retry = 0;
    let timer: number | undefined;
    let stopped = false;

    const connect = () => {
      const token = tokenStore.get();
      if (!token || stopped) return;
      const proto = location.protocol === "https:" ? "wss" : "ws";
      ws = new WebSocket(`${proto}://${location.host}/api/ws?token=${encodeURIComponent(token)}`);

      ws.onopen = () => {
        retry = 0;
        setState((s) => ({ ...s, connected: true }));
      };
      ws.onmessage = (msg) => {
        const ev = JSON.parse(msg.data) as StatusEvent;
        overrides.current.set(ev.device_id, ev.status);
        if (overrides.current.size > 5000) overrides.current.clear(); // xotira cheksiz o'smasin
        setState((s) => ({ connected: true, version: s.version + 1, overrides: new Map(overrides.current) }));
      };
      ws.onclose = () => {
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
