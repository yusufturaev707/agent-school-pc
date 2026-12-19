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
 *
 *   const { data, loading } = useApi<Summary>(`/api/stats/summary${qs({...})}`);
 */
export function useApi<T>(path: string | null): ApiState<T> {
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
  return { data, error, loading, reload };
}
