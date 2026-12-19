import { useCallback, useEffect, useState } from "react";

export type Theme = "light" | "dark";
const KEY = "school-agent.theme";

/** Saqlangan mavzu; bo'lmasa — operatsion tizim sozlamasi. */
function initialTheme(): Theme {
  const saved = localStorage.getItem(KEY);
  if (saved === "light" || saved === "dark") return saved;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

/** Sahifa ochilishi bilan (React'dan oldin) chaqiriladi — "yorug' miltillash" bo'lmasin. */
export function applyInitialTheme() {
  document.documentElement.dataset.theme = initialTheme();
}

export function useTheme(): [Theme, () => void] {
  const [theme, setTheme] = useState<Theme>(() => (document.documentElement.dataset.theme as Theme) || initialTheme());
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);
  const toggle = useCallback(() => {
    setTheme((t) => {
      const next = t === "dark" ? "light" : "dark";
      localStorage.setItem(KEY, next);
      return next;
    });
  }, []);
  return [theme, toggle];
}
