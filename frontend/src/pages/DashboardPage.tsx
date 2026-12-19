import { useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import type { AgentVersions, AlertsReport, Level, NodeInfo, Summary, TopApp } from "../api/types";
import { Breadcrumbs } from "../components/Breadcrumbs";
import { Card } from "../components/Card";
import { BarList } from "../components/charts/BarList";
import { SplitBar } from "../components/charts/SplitBar";
import { DeviceTable } from "../components/DeviceTable";
import { RangePicker } from "../components/RangePicker";
import { StatTile } from "../components/StatTile";
import { Icon, Legend, STATUS_META } from "../components/Status";
import { useApi } from "../hooks/useApi";
import { useReloadOnLive } from "../hooks/LiveStatus";
import { rangeQuery, useRange } from "../hooks/useRange";
import { fmtDateTime, fmtDuration, fmtNumber, fmtPercent } from "../lib/format";

const CHILD_TITLE: Record<Level, string> = { republic: "", region: "Viloyatlar", district: "Tumanlar", school: "Maktablar" };

export const ALERT_LABEL: Record<string, string> = {
  removed: "Komponent olib tashlandi",
  added: "Yangi komponent qo'shildi",
  replaced: "Komponent almashtirildi",
  helper_killed: "Helper to'xtatildi",
  guardian_down: "Guardian ishlamayapti",
  collector_stopped: "Collector to'xtatildi",
  binary_missing: "Agent fayli o'chirilgan",
  config_restored: "Sozlama buzilgan (tiklandi)",
  bad_command_signature: "Soxta buyruq (imzo xato)",
  failed: "Yangilanish o'rnatilmadi",
  rolled_back: "Yangilanish qaytarildi (rollback)",
};

export function DashboardPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const [range, setRange] = useRange("7d");
  const scope = { level: params.get("level"), id: params.get("id") };
  const q = qs({ ...scope, ...rangeQuery(range) });

  const node = useApi<NodeInfo>(`/api/hierarchy/node${qs(scope)}`);
  const summary = useApi<Summary>(`/api/stats/summary${q}`);
  const apps = useApi<TopApp[]>(`/api/stats/top-apps${q}&limit=15`);
  const alerts = useApi<AlertsReport>(`/api/stats/alerts${q}`);
  const versions = useApi<AgentVersions>(`/api/stats/agent-versions${q}`);

  // Kompyuterlar yoqilib/o'chganda — raqamlar o'zi yangilanadi (15 soniyada ko'pi bilan bir marta)
  useReloadOnLive(summary.reload);

  const t = summary.data?.totals;
  const level = node.data?.level;

  return (
    <>
      <div className="page-head">
        {node.data && <Breadcrumbs path={node.data.path} range={range.key} />}
        <div className="filters">
          <RangePicker value={range.key} onChange={setRange} />
        </div>
      </div>

      {summary.error && <p className="error">{summary.error}</p>}
      {t && (
        <div className={summary.loading ? "tiles is-loading" : "tiles"}>
          <StatTile label="Jami kompyuterlar" value={fmtNumber(t.total)} note={`${fmtNumber(t.broken)} tasi nosoz deb belgilangan`} />
          {(["online", "no_connection", "offline"] as const).map((s) => (
            <StatTile
              key={s}
              label={STATUS_META[s].label}
              icon={<Icon name={STATUS_META[s].icon} color={STATUS_META[s].color} />}
              value={fmtNumber(t[s])}
              note={`${fmtPercent(t.percent[s])} — hozir`}
            />
          ))}
          <StatTile label="Davrda yoqilgan" value={fmtPercent(t.percent.active)} note={`${fmtNumber(t.inactive)} tasi umuman yoqilmagan`} />
          <StatTile label="O'rtacha ish vaqti" value={fmtDuration(t.avg_uptime_seconds_per_day)} note="kuniga, bitta kompyuter" />
          <StatTile label="Ogohlantirishlar" value={fmtNumber(t.alerts)} note="hardware va himoya" />
        </div>
      )}

      {summary.data && summary.data.children.length > 0 && summary.data.child_level && (
        <ChildrenTable
          summary={summary.data}
          loading={summary.loading}
          onOpen={(id) => navigate(`/${qs({ level: summary.data!.child_level, id, range: range.key })}`)}
        />
      )}

      {level === "school" && (
        <Card title="Maktab kompyuterlari">
          <DeviceTable filter={scope} />
        </Card>
      )}

      <div className="grid-2">
        <Card
          title="Eng ko'p ishlatilgan dasturlar"
          subtitle="Faol (oldingi plandagi) oynada o'tkazilgan jami vaqt"
          loading={apps.loading}
          error={apps.error}
          empty={!apps.data?.length}
          table={<AppsTable apps={apps.data ?? []} />}
        >
          <BarList
            items={(apps.data ?? []).map((a) => ({
              key: a.app_name,
              label: a.app_name,
              value: a.seconds,
              extra: `${fmtNumber(a.devices)} ta kompyuterda`,
            }))}
            format={fmtDuration}
          />
        </Card>

        <Card
          title="Ogohlantirishlar"
          subtitle="Hardware o'zgarishi va himoyani buzishga urinishlar"
          loading={alerts.loading}
          error={alerts.error}
          empty={!alerts.data?.by_kind.length}
          table={<AlertsTable report={alerts.data} />}
        >
          <BarList
            items={(alerts.data?.by_kind ?? []).map((a) => ({
              key: `${a.category}-${a.kind}`,
              label: ALERT_LABEL[a.kind] ?? a.kind,
              value: a.n,
            }))}
            format={fmtNumber}
          />
        </Card>

        <Card
          title="Agent versiyalari"
          subtitle="Qaysi versiya nechta kompyuterda o'rnatilgan"
          loading={versions.loading}
          error={versions.error}
          empty={!versions.data?.versions.length}
        >
          <BarList
            items={(versions.data?.versions ?? []).map((v) => ({ key: v.version, label: v.version, value: v.devices }))}
            format={fmtNumber}
          />
        </Card>
      </div>
    </>
  );
}

type SortKey = "name" | "total" | "online" | "active" | "uptime" | "alerts";

/** Bola tugunlar jadvali: har qatorda holat taqsimoti. Qator bosilsa — bir pog'ona pastga. */
function ChildrenTable({ summary, loading, onOpen }: { summary: Summary; loading: boolean; onOpen: (id: number) => void }) {
  const [sort, setSort] = useState<SortKey>("name");
  const rows = useMemo(() => {
    const value = (c: Summary["children"][number]): number | string =>
      ({
        name: c.name,
        total: c.total,
        online: c.percent.online,
        active: c.percent.active,
        uptime: c.avg_uptime_seconds_per_day,
        alerts: c.alerts,
      })[sort];
    return [...summary.children].sort((a, b) => {
      const va = value(a);
      const vb = value(b);
      return typeof va === "string" ? va.localeCompare(vb as string) : (vb as number) - va;
    });
  }, [summary.children, sort]);

  const th = (key: SortKey, label: string, num = true) => (
    <th className={num ? "num" : undefined}>
      <button className={sort === key ? "sort active" : "sort"} onClick={() => setSort(key)}>
        {label}
      </button>
    </th>
  );

  return (
    <Card title={CHILD_TITLE[summary.child_level!]} subtitle="Qatorni bosing — ichkariga kirish" loading={loading}>
      <Legend items={[STATUS_META.online, STATUS_META.no_connection, STATUS_META.offline]} />
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              {th("name", "Nomi", false)}
              {th("total", "Kompyuterlar")}
              <th className="split-col">Hozirgi holat</th>
              {th("online", "Onlayn")}
              {th("active", "Davrda yoqilgan")}
              {th("uptime", "O'rtacha ish vaqti")}
              {th("alerts", "Ogohl.")}
            </tr>
          </thead>
          <tbody>
            {rows.map((c) => (
              <tr key={c.id} className="clickable" onClick={() => onOpen(c.id)}>
                <td className="link-text">{c.name}</td>
                <td className="num">{fmtNumber(c.total)}</td>
                <td className="split-col" onClick={(e) => e.stopPropagation()}>
                  <SplitBar
                    parts={(["online", "no_connection", "offline"] as const).map((s) => ({
                      key: s,
                      label: STATUS_META[s].label,
                      value: c[s],
                      color: STATUS_META[s].color,
                    }))}
                  />
                </td>
                <td className="num">{fmtPercent(c.percent.online)}</td>
                <td className="num">{fmtPercent(c.percent.active)}</td>
                <td className="num">{fmtDuration(c.avg_uptime_seconds_per_day)}</td>
                <td className="num">{c.alerts ? fmtNumber(c.alerts) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function AppsTable({ apps }: { apps: TopApp[] }) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th>Dastur</th>
          <th className="num">Vaqt</th>
          <th className="num">Kompyuterlar</th>
        </tr>
      </thead>
      <tbody>
        {apps.map((a) => (
          <tr key={a.app_name}>
            <td>{a.app_name}</td>
            <td className="num">{fmtDuration(a.seconds)}</td>
            <td className="num">{fmtNumber(a.devices)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function AlertsTable({ report }: { report?: AlertsReport }) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th>Vaqt</th>
          <th>Kompyuter</th>
          <th>Maktab</th>
          <th>Hodisa</th>
          <th>Holat</th>
        </tr>
      </thead>
      <tbody>
        {report?.latest.map((a) => (
          <tr key={a.id}>
            <td>{fmtDateTime(a.occurred_at)}</td>
            <td>
              <Link to={`/devices/${a.device_id}`}>{a.hostname}</Link>
            </td>
            <td>{a.school_name}</td>
            <td>{ALERT_LABEL[a.kind] ?? a.kind}</td>
            <td>{a.resolved_at ? <span className="muted">Ko'rib chiqilgan</span> : "Ochiq"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
