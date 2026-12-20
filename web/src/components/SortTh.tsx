import { useMemo, useState, type ReactNode } from "react";
import { Ic } from "./Icon";

/**
 * Brauzerdagi jadvalni saralash (ma'lumot to'liq kelgan kichik ro'yxatlar uchun: tumanlar, maktablar).
 * Kalit funksiyasi null qaytarsa — qator har doim oxirida (masalan, kompyuteri yo'q tumanning foizi).
 */
export type SortKeys<T> = Record<string, (row: T) => number | string | null>;

export function useSort<T>(rows: T[], keys: SortKeys<T>, initial: { key: string; dir: 1 | -1 }) {
  const [sort, setSort] = useState(initial);
  const sorted = useMemo(() => {
    const get = keys[sort.key];
    if (!get) return rows;
    const withKey = rows.map((r) => ({ r, k: get(r) }));
    withKey.sort((a, b) => {
      if (a.k === null || b.k === null) return a.k === b.k ? 0 : a.k === null ? 1 : -1;
      const c = typeof a.k === "string" ? a.k.localeCompare(String(b.k), "uz") : a.k - (b.k as number);
      return c * sort.dir;
    });
    return withKey.map((x) => x.r);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rows, sort]);
  /** Bir xil ustun qayta bosilsa — yo'nalish almashadi; yangi ustun — sonlar kamayish, matn o'sish tartibida */
  const toggle = (key: string, numeric: boolean) =>
    setSort((s) => (s.key === key ? { key, dir: s.dir === 1 ? -1 : 1 } : { key, dir: numeric ? -1 : 1 }));
  return { sorted, sort, toggle };
}

export function SortTh({
  k,
  sort,
  onSort,
  numeric = false,
  children,
  title,
}: {
  k: string;
  sort: { key: string; dir: 1 | -1 };
  onSort: (key: string, numeric: boolean) => void;
  numeric?: boolean;
  children: ReactNode;
  title?: string;
}) {
  const active = sort.key === k;
  return (
    <th className={numeric ? "num" : undefined} aria-sort={active ? (sort.dir === 1 ? "ascending" : "descending") : undefined}>
      <button type="button" className={active ? "th-sort is-active" : "th-sort"} onClick={() => onSort(k, numeric)} title={title}>
        {children} <Ic name="sort" size="xs" />
      </button>
    </th>
  );
}
