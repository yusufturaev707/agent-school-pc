import { createContext, useContext, useEffect, useState, type ReactNode } from "react";

/**
 * Sahifa sarlavhasi va "non uvoqlari" (breadcrumbs) yuqori panelda (appbar) ko'rsatiladi.
 * Sahifa o'zi e'lon qiladi:
 *
 *   usePageMeta({ title: "Kompyuterlar", crumbs: [{ label: "Respublika", to: "/" }] });
 */
export interface Crumb {
  label: string;
  to?: string;
}

export interface PageMeta {
  title: string;
  crumbs?: Crumb[];
}

const Ctx = createContext<{ meta: PageMeta; set: (m: PageMeta) => void }>({ meta: { title: "" }, set: () => {} });

export function PageMetaProvider({ children }: { children: ReactNode }) {
  const [meta, set] = useState<PageMeta>({ title: "" });
  return <Ctx.Provider value={{ meta, set }}>{children}</Ctx.Provider>;
}

export const useCurrentPageMeta = () => useContext(Ctx).meta;

export function usePageMeta(meta: PageMeta) {
  const { set } = useContext(Ctx);
  const key = JSON.stringify(meta);
  useEffect(() => {
    set(JSON.parse(key) as PageMeta);
    document.title = meta.title ? `${meta.title} — Maktab kompyuterlari` : "Maktab kompyuterlari";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, set]);
}
