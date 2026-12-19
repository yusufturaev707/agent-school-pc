import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import type { NodeInfo } from "../api/types";
import { Breadcrumbs } from "../components/Breadcrumbs";
import { Card } from "../components/Card";
import { DeviceTable } from "../components/DeviceTable";
import { useApi } from "../hooks/useApi";

/** Kompyuterlar qidiruvi: holat, texnik holat va nom bo'yicha filtr (joriy ierarxiya doirasida). */
export function DevicesPage() {
  const [params, setParams] = useSearchParams();
  const scope = { level: params.get("level"), id: params.get("id") };
  const status = params.get("status") ?? "";
  const condition = params.get("condition") ?? "";
  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs(scope)}`);

  // Qidiruv maydoni: har harfda emas, yozib bo'lgach 300ms dan keyin so'rov yuboriladi
  const [search, setSearch] = useState(params.get("q") ?? "");
  const [q, setQ] = useState(search);
  useEffect(() => {
    const t = window.setTimeout(() => setQ(search.trim()), 300);
    return () => window.clearTimeout(t);
  }, [search]);

  const setParam = (key: string, value: string) =>
    setParams((p) => {
      if (value) p.set(key, value);
      else p.delete(key);
      return p;
    });

  return (
    <>
      <div className="page-head">
        {node.data && <Breadcrumbs path={node.data.path} range="" base="/devices" />}
        <div className="filters">
          <label className="filter">
            <span className="muted small">Holat</span>
            <select value={status} onChange={(e) => setParam("status", e.target.value)}>
              <option value="">Hammasi</option>
              <option value="online">Onlayn</option>
              <option value="no_connection">Yoniq, aloqa yo'q</option>
              <option value="offline">O'chiq</option>
            </select>
          </label>
          <label className="filter">
            <span className="muted small">Texnik holati</span>
            <select value={condition} onChange={(e) => setParam("condition", e.target.value)}>
              <option value="">Hammasi</option>
              <option value="working">Ishchi</option>
              <option value="broken">Nosoz</option>
            </select>
          </label>
          <label className="filter">
            <span className="muted small">Kompyuter nomi</span>
            <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="PC-12…" />
          </label>
        </div>
      </div>
      <Card title="Kompyuterlar">
        <DeviceTable filter={{ ...scope, status, condition, q }} />
      </Card>
    </>
  );
}
