import { useCallback, useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { qs } from "../api/client";
import type { DeviceRow, NodeInfo } from "../api/types";
import { Card } from "../components/Card";
import { DeviceTable } from "../components/DeviceTable";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { ConditionBadge, STATUS_META, StatusBadge } from "../components/Status";
import { Sheet } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { fmtAgo, fmtNumber } from "../lib/format";
import { OS_LABEL } from "../lib/labels";

const STATUS_OPTIONS = [
  { key: "online", label: STATUS_META.online.label, color: STATUS_META.online.color },
  { key: "no_connection", label: STATUS_META.no_connection.label, color: STATUS_META.no_connection.color },
  { key: "offline", label: STATUS_META.offline.label, color: STATUS_META.offline.color },
];
const CONDITION_OPTIONS = [
  { key: "working", label: "Ishchi", color: "var(--status-good)" },
  { key: "broken", label: "Nosoz", color: "var(--status-critical)" },
];

/** Kompyuterlar qidiruvi: holat, texnik holat va nom bo'yicha filtr (joriy ierarxiya doirasida). */
export function DevicesPage() {
  const [params, setParams] = useSearchParams();
  const scope = { level: params.get("level"), id: params.get("id") };
  const status = params.get("status") ?? "";
  const condition = params.get("condition") ?? "";
  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs(scope)}`);
  const [selected, setSelected] = useState<DeviceRow | null>(null);

  // Faset raqamlari: holat va texnik holat bo'yicha nechta kompyuter (filtrlar bir-biriga ta'sir qiladi)
  const [nonce, setNonce] = useState(0);
  useReloadOnLive(useCallback(() => setNonce((n) => n + 1), []), 20_000);
  const byStatus = useAnalytics({ metrics: ["devices"], dimensions: ["status"], filters: condition ? { condition: [condition] } : undefined }, scope, nonce);
  const byCondition = useAnalytics({ metrics: ["devices"], dimensions: ["condition"], filters: status ? { status: [status] } : undefined }, scope, nonce);
  const count = (res: typeof byStatus, key: string) => res.data?.rows.find((r) => r.dims[0].key === key)?.values[0] ?? 0;

  usePageMeta({
    title: "Kompyuterlar",
    crumbs: (node.data?.path ?? []).map((p) => ({ label: p.name, to: `/devices${qs({ level: p.level, id: p.id })}` })),
  });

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

  const facet = (title: string, key: string, value: string, options: typeof STATUS_OPTIONS, res: typeof byStatus) => (
    <details className="facet" open>
      <summary>
        {title}
        {value && <span className="facet__n">1</span>}
      </summary>
      <div className="facet__body">
        {options.map((o) => {
          const n = count(res, o.key);
          return (
            <label key={o.key} className={n === 0 && value !== o.key ? "check is-zero" : "check"}>
              <input type="radio" name={key} checked={value === o.key} onChange={() => setParam(key, o.key)} />
              <i className="sw" style={{ background: o.color }} />
              <span>{o.label}</span>
              <em>{fmtNumber(n)}</em>
            </label>
          );
        })}
        <label className="check">
          <input type="radio" name={key} checked={!value} onChange={() => setParam(key, "")} />
          <span>Hammasi</span>
        </label>
      </div>
    </details>
  );

  const active = [
    status && { key: "status", label: "Holat", value: STATUS_OPTIONS.find((o) => o.key === status)?.label ?? status },
    condition && { key: "condition", label: "Texnik holati", value: CONDITION_OPTIONS.find((o) => o.key === condition)?.label ?? condition },
    q && { key: "q", label: "Nomi", value: q },
  ].filter(Boolean) as { key: string; label: string; value: string }[];

  return (
    <div className="layout-2">
      <aside className="side facets" aria-label="Filtrlar">
        <div className="facets__head">
          <h2>
            <Ic name="filter" size="s" /> Filtrlar
          </h2>
          {active.length > 0 && (
            <button
              className="text-btn"
              onClick={() => {
                setSearch("");
                setParams((p) => {
                  ["status", "condition", "q"].forEach((k) => p.delete(k));
                  return p;
                });
              }}
            >
              Tozalash
            </button>
          )}
        </div>
        <div style={{ padding: "0 16px 12px 20px" }}>
          <label className="search" style={{ height: 44 }}>
            <Ic name="search" size="s" />
            <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Kompyuter nomi…" aria-label="Kompyuter nomi" style={{ border: 0, minHeight: 0, padding: 0, background: "transparent" }} />
          </label>
        </div>
        {facet("Holat", "status", status, STATUS_OPTIONS, byStatus)}
        {facet("Texnik holati", "condition", condition, CONDITION_OPTIONS, byCondition)}
      </aside>

      <div className="main-col">
        {active.length > 0 && (
          <div className="active-filters">
            {active.map((a) => (
              <button
                key={a.key}
                className="input-chip"
                onClick={() => {
                  if (a.key === "q") setSearch("");
                  setParam(a.key, "");
                }}
                title="Filtrni olib tashlash"
              >
                <b>{a.label}:</b> <span>{a.value}</span> <Ic name="close" size="xs" />
              </button>
            ))}
          </div>
        )}
        <Card title="Kompyuterlar ro'yxati" subtitle="Qatorni bosing — tezkor ko'rish; nomini bosing — to'liq kartochka">
          <DeviceTable filter={{ ...scope, status, condition, q }} onSelect={setSelected} selected={selected?.id} />
        </Card>
      </div>

      {selected && (
        <Sheet
          title={selected.hostname}
          onClose={() => setSelected(null)}
          footer={
            <>
              <Link className="btn" to={`/devices/${selected.id}`}>
                <Ic name="external" size="xs" /> Kartochkani ochish
              </Link>
              <button className="btn-ghost" onClick={() => setSelected(null)}>
                Yopish
              </button>
            </>
          }
        >
          <div className="row row--wrap">
            <StatusBadge status={selected.status} />
            <ConditionBadge condition={selected.condition} />
          </div>
          <dl className="kv">
            <dt>Maktab</dt>
            <dd>{selected.school_name}</dd>
            <dt>Oxirgi aloqa</dt>
            <dd>{fmtAgo(selected.last_seen_at)}</dd>
            <dt>Operatsion tizim</dt>
            <dd>
              {OS_LABEL[selected.os]} {selected.os_version}
            </dd>
            <dt>Agent versiyasi</dt>
            <dd className="mono">{selected.agent_version ?? "—"}</dd>
            <dt>ID</dt>
            <dd className="mono small">{selected.id}</dd>
          </dl>
        </Sheet>
      )}
    </div>
  );
}
