import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { isRangeKey, resolveRange, type DateRange, type RangeKey } from "../lib/range";

/**
 * Sana oralig'i URL'da saqlanadi (?range=7d) — havolani nusxalab yuborsangiz,
 * hamkasbingiz aynan shu ko'rinishni ko'radi.
 */
export function useRange(fallback: RangeKey = "7d"): [DateRange, (key: RangeKey) => void] {
  const [params, setParams] = useSearchParams();
  const raw = params.get("range");
  const key = isRangeKey(raw) ? raw : fallback;
  const range = useMemo(() => resolveRange(key), [key]);

  const setKey = (k: RangeKey) =>
    setParams((p) => {
      p.set("range", k);
      return p;
    });
  return [range, setKey];
}

/** API uchun: {from, to} ISO formatda */
export const rangeQuery = (r: DateRange) => ({ from: r.from.toISOString(), to: r.to.toISOString() });
