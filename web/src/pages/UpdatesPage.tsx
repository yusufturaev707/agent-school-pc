import { useState } from "react";
import { Link } from "react-router-dom";
import { api, qs } from "../api/client";
import type { AgentVersions, Release } from "../api/types";
import { useCan } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { usePageMeta } from "../components/PageMeta";
import { useApi } from "../hooks/useApi";
import { rangeQuery, useRange } from "../hooks/useRange";
import { fmtBytes, fmtDateTime, fmtNumber } from "../lib/format";

const STEPS = [0, 1, 10, 50, 100]; // spec: bosqichma-bosqich 1% -> 10% -> 50% -> 100%

/**
 * Agent relizlari va bosqichma-bosqich tarqatish (staged rollout).
 * Yangi reliz CI tomonidan 0% bilan qo'shiladi; admin bu yerda foizni oshiradi
 * yoki muammo bo'lsa "To'xtatish" ni bosadi.
 */
export function UpdatesPage() {
  usePageMeta({ title: "Yangilanishlar", crumbs: [{ label: "Agent relizlari va bosqichma-bosqich tarqatish" }] });
  const releases = useApi<Release[]>("/api/updates/releases");
  const regions = useApi<{ level: string; items: { id: number; name: string }[] }>("/api/hierarchy/children?level=republic");
  const [range] = useRange("30d");
  const versions = useApi<AgentVersions>(`/api/stats/agent-versions${qs(rangeQuery(range))}`);
  const [editing, setEditing] = useState<number | null>(null);
  // Ko'rish — updates.view; tarqatishni sozlash — updates.manage (server ham tekshiradi)
  const canManage = useCan()("updates.manage");

  return (
    <>
      <div className="page-head">
        <p>
          Yangi agent versiyasini avval kichik ulushga (1% → 10% → 50% → 100%) tarqating; muammo chiqsa — to'xtating.
          {!canManage && " Sizda faqat ko'rish huquqi bor."}
        </p>
      </div>

      <Card title="Relizlar" loading={releases.loading} error={releases.error} empty={!releases.data?.length}>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Versiya</th>
                <th>Platforma</th>
                <th className="num">Tarqatish</th>
                <th>Hudud filtri</th>
                <th className="num">O'rnatilgan</th>
                <th className="num">Hajmi</th>
                <th>Qo'shilgan</th>
                {canManage && <th />}
              </tr>
            </thead>
            <tbody>
              {releases.data?.map((r) => (
                <tr key={r.id}>
                  <td className="mono">{r.version}</td>
                  <td>{r.platform}</td>
                  <td className="num">{r.is_paused ? <strong>To'xtatilgan</strong> : `${r.rollout_percent}%`}</td>
                  <td className="muted small">
                    {r.region_ids.length || r.district_ids.length ? `${r.region_ids.length} viloyat, ${r.district_ids.length} tuman` : "Hamma hudud"}
                  </td>
                  <td className="num">{fmtNumber(r.installed_devices)}</td>
                  <td className="num">{fmtBytes(r.size_bytes)}</td>
                  <td className="muted">{fmtDateTime(r.created_at)}</td>
                  {canManage && (
                    <td>
                      <button className="btn-ghost" onClick={() => setEditing(editing === r.id ? null : r.id)}>
                        {editing === r.id ? "Yopish" : "Sozlash"}
                      </button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {canManage && editing !== null && releases.data && (
          <RolloutForm
            key={editing}
            release={releases.data.find((r) => r.id === editing)!}
            regions={regions.data?.items ?? []}
            onSaved={() => {
              setEditing(null);
              releases.reload();
            }}
          />
        )}
      </Card>

      <Card
        title="Rollback'lar (oxirgi 30 kun)"
        subtitle="Yangi versiya 10 daqiqa ichida sog'lom ishlamagan yoki 3 marta qulagan — Guardian eski versiyaga qaytargan"
        loading={versions.loading}
        empty={!versions.data?.rollbacks.length}
      >
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Vaqt</th>
                <th>Kompyuter</th>
                <th>Versiya</th>
                <th>Sabab</th>
              </tr>
            </thead>
            <tbody>
              {versions.data?.rollbacks.map((r) => (
                <tr key={`${r.device_id}-${r.occurred_at}`}>
                  <td className="muted">{fmtDateTime(r.occurred_at)}</td>
                  <td>
                    <Link to={`/devices/${r.device_id}`}>{r.hostname}</Link>
                  </td>
                  <td className="mono">
                    {/* from = muammoli yangi versiya, to = qaytarilgan eski versiya */}
                    {r.from_version} → {r.to_version}
                  </td>
                  <td>{r.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  );
}

function RolloutForm({ release, regions, onSaved }: { release: Release; regions: { id: number; name: string }[]; onSaved: () => void }) {
  const [percent, setPercent] = useState(release.rollout_percent);
  const [regionIds, setRegionIds] = useState<number[]>(release.region_ids);
  const [paused, setPaused] = useState(release.is_paused);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      await api(`/api/updates/releases/${release.id}/rollout`, {
        method: "PUT",
        body: { rollout_percent: percent, region_ids: regionIds, district_ids: release.district_ids, is_paused: paused },
      });
      onSaved();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const toggleRegion = (id: number) => setRegionIds((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]));

  return (
    <div className="rollout-form">
      <h3>
        {release.version} · {release.platform}
      </h3>
      <div className="field">
        <span className="muted small">Qancha kompyuterga tarqatilsin</span>
        <div className="segmented">
          {STEPS.map((s) => (
            <button key={s} className={percent === s ? "active" : undefined} onClick={() => setPercent(s)}>
              {s}%
            </button>
          ))}
        </div>
      </div>
      <div className="field">
        <span className="muted small">Faqat tanlangan viloyatlar (hech biri tanlanmasa — hammasi)</span>
        <div className="chips">
          {regions.map((r) => (
            <label key={r.id} className={regionIds.includes(r.id) ? "chip active" : "chip"}>
              <input type="checkbox" checked={regionIds.includes(r.id)} onChange={() => toggleRegion(r.id)} />
              {r.name}
            </label>
          ))}
        </div>
      </div>
      <label className="check">
        <input type="checkbox" checked={paused} onChange={(e) => setPaused(e.target.checked)} />
        Tarqatishni to'xtatish (muammo aniqlansa)
      </label>
      {error && <p className="error">{error}</p>}
      <button className="btn" onClick={save} disabled={saving}>
        Saqlash
      </button>
    </div>
  );
}
