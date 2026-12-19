import { Link } from "react-router-dom";
import type { PathItem } from "../api/types";
import { qs } from "../api/client";

/** Respublika / Toshkent sh. / Chilonzor / 12-maktab — har biri bosiladigan havola. */
export function Breadcrumbs({ path, range, base = "/" }: { path: PathItem[]; range: string; base?: string }) {
  return (
    <nav className="crumbs" aria-label="Ierarxiya">
      {path.map((p, i) => {
        const last = i === path.length - 1;
        const href = base + qs({ level: p.level, id: p.id, range });
        return (
          <span key={`${p.level}-${p.id}`}>
            {i > 0 && <span className="crumb-sep">/</span>}
            {last ? <strong>{p.name}</strong> : <Link to={href}>{p.name}</Link>}
          </span>
        );
      })}
    </nav>
  );
}
