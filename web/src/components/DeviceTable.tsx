import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { qs } from "../api/client";
import type { DeviceRow, Page } from "../api/types";
import { useApi } from "../hooks/useApi";
import { useLiveStatus } from "../hooks/LiveStatus";
import { fmtAgo, fmtNumber } from "../lib/format";
import { OS_LABEL } from "../lib/labels";
import { Ic } from "./Icon";
import { ConditionBadge, StatusBadge } from "./Status";

export interface DeviceFilter {
  level?: string | null;
  id?: string | number | null;
  status?: string;
  condition?: string;
  q?: string;
}

const PAGE_SIZE = 50;

/**
 * Kompyuterlar ro'yxati (sahifalab). Holat ustuni WebSocket orqali jonli yangilanadi.
 * `onSelect` berilsa — qator bosilganda chaqiriladi (masalan, yon panelda tezkor ko'rish).
 */
export function DeviceTable({ filter, onSelect, selected }: { filter: DeviceFilter; onSelect?: (d: DeviceRow) => void; selected?: string }) {
  const [page, setPage] = useState(1);
  const filterKey = JSON.stringify(filter);
  useEffect(() => setPage(1), [filterKey]); // filtr o'zgarsa — birinchi sahifaga

  const { data, error, loading } = useApi<Page<DeviceRow>>(`/api/devices${qs({ ...filter, page, page_size: PAGE_SIZE })}`);
  const { overrides } = useLiveStatus();
  const pages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1;

  if (error) return <p className="error">{error}</p>;
  return (
    <div className={loading ? "is-loading" : undefined}>
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Kompyuter</th>
              <th>Maktab</th>
              <th>Holat</th>
              <th>Oxirgi aloqa</th>
              <th>Texnik holati</th>
              <th>OS</th>
              <th>Agent</th>
            </tr>
          </thead>
          <tbody>
            {data?.items.map((d) => (
              <tr
                key={d.id}
                className={[onSelect && "is-clickable", selected === d.id && "is-selected"].filter(Boolean).join(" ") || undefined}
                onClick={onSelect && (() => onSelect({ ...d, status: overrides.get(d.id) ?? d.status }))}
              >
                <td>
                  <Link to={`/devices/${d.id}`} onClick={(e) => e.stopPropagation()}>
                    <b>{d.hostname}</b>
                  </Link>
                  <div className="sub">{d.os_version || OS_LABEL[d.os]}</div>
                </td>
                <td>{d.school_name}</td>
                <td>
                  <StatusBadge status={overrides.get(d.id) ?? d.status} />
                </td>
                <td className="muted">{fmtAgo(d.last_seen_at)}</td>
                <td>
                  <ConditionBadge condition={d.condition} />
                </td>
                <td title={d.os_version}>{OS_LABEL[d.os]}</td>
                <td className="mono">{d.agent_version ?? "—"}</td>
              </tr>
            ))}
            {data?.items.length === 0 && (
              <tr>
                <td colSpan={7} className="muted empty">
                  Kompyuter topilmadi
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {data && (
        <div className="pager">
          <span className="muted small">Jami: {fmtNumber(data.total)} ta</span>
          <span className="pager__btns">
            <span className="small">
              {page} / {pages}
            </span>
            <button className="icon-btn" disabled={page <= 1} onClick={() => setPage(page - 1)} aria-label="Oldingi sahifa">
              <Ic name="chevron" className="flip" />
            </button>
            <button className="icon-btn" disabled={page >= pages} onClick={() => setPage(page + 1)} aria-label="Keyingi sahifa">
              <Ic name="chevron" />
            </button>
          </span>
        </div>
      )}
    </div>
  );
}
