import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { qsMulti } from "../api/client";
import type { DeviceRow, Page } from "../api/types";
import { useApi } from "../hooks/useApi";
import { useLiveStatus } from "../hooks/LiveStatus";
import { fmtAgo, fmtNumber } from "../lib/format";
import { DISK_TYPE_LABEL, GPU_TYPE_LABEL, fmtDiskGb } from "../lib/hardware";
import { OS_LABEL } from "../lib/labels";
import { netMatch, type NetMatch } from "../lib/network";
import { Ic } from "./Icon";
import { ConditionBadge, StatusBadge } from "./Status";

/** So'rov parametrlari: doira (level/id), qidiruv (q) va filtrlar (bir nechta qiymat — massiv). */
export type DeviceFilter = Record<string, string | number | null | undefined | readonly string[]>;

/** Server saralash kalitlari (GET /api/devices?sort=) */
export type DeviceSort = "" | "hostname" | "school" | "last_seen" | "ip" | "cpu" | "ram" | "disk";

const PAGE_SIZE = 50;

/**
 * Kompyuterlar ro'yxati (sahifalab). Holat ustuni WebSocket orqali jonli yangilanadi.
 * `hardware` — Kompyuterlar sahifasi ko'rinishi: protsessor, videokarta, RAM, disk ustunlari va saralash.
 * `onSelect` berilsa — qator bosilganda chaqiriladi (masalan, yon panelda tezkor ko'rish).
 */
export function DeviceTable({
  filter,
  onSelect,
  selected,
  hardware,
  sort = "",
  onSort,
  reloadKey = 0,
}: {
  filter: DeviceFilter;
  onSelect?: (d: DeviceRow) => void;
  selected?: string;
  hardware?: boolean;
  sort?: DeviceSort;
  onSort?: (s: DeviceSort) => void;
  reloadKey?: number;
}) {
  const [page, setPage] = useState(1);
  const filterKey = JSON.stringify(filter) + sort;
  useEffect(() => setPage(1), [filterKey]); // filtr yoki saralash o'zgarsa — birinchi sahifaga

  const { data, error, loading, reload } = useApi<Page<DeviceRow>>(`/api/devices${qsMulti({ ...filter, sort, page, page_size: PAGE_SIZE })}`);
  useEffect(() => {
    if (reloadKey) reload();
  }, [reloadKey, reload]);
  const { overrides } = useLiveStatus();
  const pages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1;

  if (error) return <p className="error">{error}</p>;

  // Saralash yo'nalishi serverda belgilangan: nomlar — alifbo bo'yicha, signal/RAM/disk — kattasidan
  const th = (label: string, key: DeviceSort, title: string) => {
    if (!onSort) return <th>{label}</th>;
    const active = sort === key || (key === "school" && sort === "");
    return (
      <th>
        <button className={active ? "th-sort is-active" : "th-sort"} aria-pressed={active} onClick={() => onSort(key)} title={title}>
          {label} <Ic name="sort" size="xs" />
        </button>
      </th>
    );
  };
  const cols = 8;
  const q = typeof filter.q === "string" ? filter.q : "";

  return (
    <div className={loading ? "is-loading" : undefined}>
      <div className="table-wrap">
        <table className={hardware ? "table table--devices" : "table"}>
          <thead>
            {hardware ? (
              <tr>
                {th("Kompyuter", "hostname", "Nomi bo'yicha (A–Z)")}
                {th("Maktab", "school", "Maktab nomi bo'yicha (A–Z)")}
                {th("Holat", "last_seen", "Oxirgi signal — yangisidan")}
                {th("Tarmoq", "ip", "Ichki IP bo'yicha (tartib bilan)")}
                {th("Protsessor", "cpu", "Ishlab chiqaruvchi, so'ng avlod — yangisidan")}
                <th>Videokarta</th>
                {th("RAM", "ram", "RAM hajmi — kattasidan")}
                {th("Disk", "disk", "Disk hajmi — kattasidan")}
              </tr>
            ) : (
              <tr>
                <th>Kompyuter</th>
                <th>Maktab</th>
                <th>Holat</th>
                <th>Oxirgi aloqa</th>
                <th>Tarmoq</th>
                <th>Texnik holati</th>
                <th>OS</th>
                <th>Agent</th>
              </tr>
            )}
          </thead>
          <tbody>
            {data?.items.map((d) => {
              const status = overrides.get(d.id) ?? d.status;
              return (
                <tr
                  key={d.id}
                  className={[onSelect && "is-clickable", selected === d.id && "is-selected"].filter(Boolean).join(" ") || undefined}
                  onClick={onSelect && (() => onSelect({ ...d, status }))}
                >
                  <td>
                    <Link to={`/devices/${d.id}`} onClick={(e) => e.stopPropagation()}>
                      <b>{d.hostname}</b>
                    </Link>
                    <div className="sub">{d.os_version || OS_LABEL[d.os]}</div>
                  </td>
                  {hardware ? (
                    <>
                      <td>
                        {d.school_name}
                        <div className="sub">{[d.district_name, d.region_name].filter(Boolean).join(", ")}</div>
                      </td>
                      <td>
                        <StatusBadge status={status} />
                        <div className="sub" style={{ marginTop: 4 }}>
                          {fmtAgo(d.last_seen_at)}
                        </div>
                      </td>
                      <td>
                        <NetCell d={d} q={q} />
                      </td>
                      <td>
                        {d.cpu_model ? (
                          <>
                            {d.cpu_vendor && !d.cpu_model.startsWith(d.cpu_vendor) ? `${d.cpu_vendor} ` : ""}
                            {d.cpu_model}
                            <div className="sub">{d.cpu_gen || "Avlodi aniqlanmadi"}</div>
                          </>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                      <td>
                        {d.gpu_model ? (
                          <>
                            {d.gpu_model}
                            <div className="sub">{GPU_TYPE_LABEL[d.gpu_type ?? ""] ?? "Turi noma'lum"}</div>
                          </>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                      <td>
                        {d.ram_gb != null ? (
                          <>
                            <b>{d.ram_gb} GB</b>
                            <div className="sub">{d.ram_type || "Turi noma'lum"}</div>
                          </>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                      <td>
                        {d.disk_type || d.disk_gb != null ? (
                          <>
                            {DISK_TYPE_LABEL[d.disk_type ?? ""] ?? "Turi noma'lum"}
                            <div className="sub">{fmtDiskGb(d.disk_gb)}</div>
                          </>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                    </>
                  ) : (
                    <>
                      <td>{d.school_name}</td>
                      <td>
                        <StatusBadge status={status} />
                      </td>
                      <td className="muted">{fmtAgo(d.last_seen_at)}</td>
                      <td>
                        <NetCell d={d} q={q} />
                      </td>
                      <td>
                        <ConditionBadge condition={d.condition} />
                      </td>
                      <td title={d.os_version}>{OS_LABEL[d.os]}</td>
                      <td className="mono">{d.agent_version ?? "—"}</td>
                    </>
                  )}
                </tr>
              );
            })}
            {data?.items.length === 0 && (
              <tr>
                <td colSpan={cols} className="muted empty">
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

/**
 * Tarmoq ustuni: ichki IP (asosiy), ostida MAC va tashqi IP. Qidiruv shu maydonlardan biriga
 * mos kelgan bo'lsa — o'sha qiymat ajratib ko'rsatiladi (nima uchun topilgani ko'rinsin).
 */
function NetCell({ d, q }: { d: DeviceRow; q: string }) {
  if (!d.local_ip && !d.mac && !d.public_ip) return <span className="muted" title="Agent hali yubormagan (eski versiya)">—</span>;
  const hit = netMatch(d, q);
  const v = (field: NetMatch, value: string | null | undefined) =>
    value ? <span className={hit === field ? "net-hit" : undefined}>{value}</span> : <span className="muted">—</span>;
  return (
    <div className="net-cell">
      <b className="mono">{v("local_ip", d.local_ip)}</b>
      <div className="sub mono" title="Faol tarmoq kartasining MAC manzili">
        {v("mac", d.mac)}
      </div>
      {d.public_ip && (
        <div className="sub" title="Server ko'rgan tashqi manzil">
          tashqi <span className="mono">{v("public_ip", d.public_ip)}</span>
        </div>
      )}
    </div>
  );
}
