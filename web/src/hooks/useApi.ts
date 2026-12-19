import { useCallback, useEffect, useState } from "react";
import { api } from "../api/client";

export interface ApiState<T> {
  data: T | undefined;
  error: string | null;
  /** Yangi ma'lumot kelyapti. Eski `data` saqlanadi — sahifa "sakramaydi". */
  loading: boolean;
  reload: () => void;
}

/**
 * GET so'rov: `path` o'zgarsa — qayta yuklaydi. `path = null` — hech narsa qilmaydi.
 * `refreshMs` — shuncha vaqtda bir qayta yuklash (faqat sahifa ko'rinib turganda; yashirin
 * tabda so'rov yuborilmaydi, qaytib kelganda darhol yangilanadi).
 *
 *   const { data, loading } = useApi<Summary>(`/api/stats/summary${qs({...})}`, { refreshMs: 30_000 });
 */
export function useApi<T>(path: string | null, opts: { refreshMs?: number } = {}): ApiState<T> {
  const [data, setData] = useState<T>();
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(path !== null);
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    if (path === null) return;
    let cancelled = false; // eski so'rov javobi yangisining ustiga yozilmasin
    setLoading(true);
    api<T>(path)
      .then((d) => {
        if (!cancelled) {
          setData(d);
          setError(null);
        }
      })
      .catch((e: Error) => !cancelled && setError(e.message))
      .finally(() => !cancelled && setLoading(false));
    return () => {
      cancelled = true;
    };
  }, [path, nonce]);

  const reload = useCallback(() => setNonce((n) => n + 1), []);
  useRefresh(path === null ? 0 : (opts.refreshMs ?? 0), reload);
  return { data, error, loading, reload };
}

/** Davriy yangilash: `ms` da bir `reload` (0 — o'chiq). Yashirin tabda kutadi. */
export function useRefresh(ms: number, reload: () => void) {
  useEffect(() => {
    if (!ms) return;
    let last = Date.now();
    const tick = () => {
      if (document.visibilityState !== "visible") return;
      last = Date.now();
      reload();
    };
    const t = window.setInterval(() => Date.now() - last >= ms - 50 && tick(), Math.min(ms, 15_000));
    const onVis = () => document.visibilityState === "visible" && Date.now() - last >= ms && tick();
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.clearInterval(t);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [ms, reload]);
}
