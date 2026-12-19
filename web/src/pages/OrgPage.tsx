import { useMemo, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import { ORG_TEXT, createOrg, deleteOrg, orgChildrenPath, updateOrg, type OrgChildren, type OrgInput, type OrgItem, type OrgKind } from "../api/org";
import type { Level, NodeInfo, User } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Sheet, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { fmtNumber } from "../lib/format";

/*
 * Tuzilmani boshqarish: viloyat → tuman → maktab qo'shish, tahrirlash, o'chirish.
 *
 * Sahifa "Hududlar" kabi pog'onama-pog'ona ishlaydi (URL: ?level=region&id=8): har pog'onada
 * shu tugunning bolalari jadvali. Nomini bosish — ichkariga kirish.
 * Kim nima qila olishini server aytadi (can_manage) — tugmalar shunga qarab ko'rinadi;
 * baribir har so'rovda server qayta tekshiradi.
 */
export function OrgPage() {
  const user = useUser();
  const [params, setParams] = useSearchParams();
  const level = params.get("level") as Level | null;
  const id = params.get("id");
  const scopeQs = level ? qs({ level, id: level === "republic" ? undefined : id }) : ""; // bo'sh — o'z doirasi

  const node = useApi<NodeInfo>(`/api/hierarchy/node${scopeQs}`);
  const list = useApi<OrgChildren>(`/api/org/children${scopeQs}`);
  const [term, setTerm] = useState("");
  const [form, setForm] = useState<{ item: OrgItem | null } | null>(null); // null item — yangi qo'shish
  const [removing, setRemoving] = useState<OrgItem | null>(null);
  const [toast, showToast] = useToast();

  const kind = list.data?.level ?? null;
  const text = kind ? ORG_TEXT[kind] : null;
  const canManage = !!list.data?.can_manage;
  const path = node.data?.path ?? [];
  const regionId = path.find((p) => p.level === "region")?.id ?? null;
  const districtId = path.find((p) => p.level === "district")?.id ?? null;

  usePageMeta({
    title: node.data ? (node.data.level === "republic" ? "Tuzilmani boshqarish" : node.data.name) : "Tuzilmani boshqarish",
    crumbs: path.slice(0, -1).map((p) => ({ label: p.name, to: `/org${qs({ level: p.level, id: p.id })}` })),
  });

  const items = useMemo(() => {
    const t = term.trim().toLowerCase();
    const all = list.data?.items ?? [];
    return t ? all.filter((x) => x.name.toLowerCase().includes(t) || x.code.toLowerCase().includes(t)) : all;
  }, [list.data, term]);

  const open = (x: OrgItem) => kind !== "school" && setParams({ level: kind!, id: String(x.id) });
  const done = (msg: string) => {
    setForm(null);
    setRemoving(null);
    list.reload();
    showToast(msg);
  };

  if (list.data && !kind) {
    return (
      <Card title="Tuzilma">
        <p className="muted">Maktab ichida boshqariladigan tuzilma yo'q. Maktab nomi, kodi va joylashuvini tuman yoki viloyat admini o'zgartiradi.</p>
      </Card>
    );
  }

  return (
    <>
      <div className="page-head">
        <p>
          {kind === "region" && "Viloyatlar ro'yxati. Viloyatni bosing — uning tumanlari ochiladi."}
          {kind === "district" && "Tumanlar. Tumanni bosing — maktablari ochiladi. Tuman kodiga SOATO kodini yozsangiz, xaritada chegarasi avtomatik topiladi."}
          {kind === "school" && "Maktablar. Joylashuvni xaritada belgilash mumkin; maktabni boshqa tumanga ko'chirsangiz, kompyuterlari ham birga o'tadi."}
          {!canManage && list.data && " Sizda faqat ko'rish huquqi bor."}
        </p>
      </div>

      <Card
        title={text ? `${text.many} (${fmtNumber(list.data?.items.length ?? 0)})` : "Yuklanmoqda…"}
        loading={list.loading}
        error={list.error}
        actions={
          <>
            <input type="search" placeholder="Nomi yoki kodi…" value={term} onChange={(e) => setTerm(e.target.value)} aria-label="Qidirish" className="org-search" />
            {canManage && text && (
              <button className="btn" onClick={() => setForm({ item: null })}>
                <Ic name="plus" size="s" /> {text.add}
              </button>
            )}
          </>
        }
      >
        {items.length === 0 ? (
          <p className="muted empty">{term ? "Hech narsa topilmadi" : `Hali ${text?.one ?? ""} qo'shilmagan`}</p>
        ) : (
          <div className="table-wrap">
            <table className="table org-table">
              <thead>
                <tr>
                  <th>Nomi</th>
                  <th>Kod</th>
                  {kind === "region" && <th className="num">Tumanlar</th>}
                  {kind !== "school" && <th className="num">Maktablar</th>}
                  {kind === "school" && <th>Joylashuv</th>}
                  <th className="num">Kompyuterlar</th>
                  <th className="num">Foydalanuvchilar</th>
                  {canManage && <th className="org-actions-h" aria-label="Amallar" />}
                </tr>
              </thead>
              <tbody>
                {items.map((x) => (
                  <tr key={x.id} className={kind !== "school" ? "is-clickable" : undefined} onClick={() => open(x)}>
                    <td>
                      {kind === "school" ? (
                        <Link to={`/explore${qs({ level: "school", id: x.id })}`} onClick={(e) => e.stopPropagation()}>
                          {x.name}
                        </Link>
                      ) : (
                        <span className="org-name">
                          {x.name} <Ic name="chevron" size="xs" />
                        </span>
                      )}
                    </td>
                    <td className="mono">{x.code}</td>
                    {kind === "region" && <td className="num">{fmtNumber(x.children)}</td>}
                    {kind !== "school" && <td className="num">{fmtNumber(x.schools)}</td>}
                    {kind === "school" && (
                      <td>
                        <Link to={`/map${qs({ level: "school", id: x.id })}`} onClick={(e) => e.stopPropagation()} className={x.latitude != null ? "chip chip--success" : "chip"}>
                          <Ic name="map" size="xs" /> {x.latitude != null ? "Belgilangan" : "Belgilanmagan"}
                        </Link>
                      </td>
                    )}
                    <td className="num">{fmtNumber(x.devices)}</td>
                    <td className="num">{fmtNumber(x.users)}</td>
                    {canManage && (
                      <td className="org-actions" onClick={(e) => e.stopPropagation()}>
                        <button className="icon-btn" title="Tahrirlash" aria-label={`${x.name} — tahrirlash`} onClick={() => setForm({ item: x })}>
                          <Ic name="edit" size="s" />
                        </button>
                        <button className="icon-btn" title="O'chirish" aria-label={`${x.name} — o'chirish`} onClick={() => setRemoving(x)}>
                          <Ic name="trash" size="s" />
                        </button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {form && kind && (
        <OrgForm
          kind={kind}
          item={form.item}
          user={user}
          parentId={kind === "district" ? regionId : kind === "school" ? districtId : null}
          regionId={regionId}
          onClose={() => setForm(null)}
          onDone={done}
        />
      )}
      {removing && kind && <ConfirmDelete kind={kind} item={removing} onClose={() => setRemoving(null)} onDone={done} />}
      {toast}
    </>
  );
}

// ---------------------------------------------------------------- qo'shish / tahrirlash

function OrgForm(props: { kind: OrgKind; item: OrgItem | null; user: User; parentId: number | null; regionId: number | null; onClose: () => void; onDone: (msg: string) => void }) {
  const { kind, item, user, parentId, regionId, onClose, onDone } = props;
  const text = ORG_TEXT[kind];
  const [name, setName] = useState(item?.name ?? "");
  const [code, setCode] = useState(item?.code ?? "");
  const [parent, setParent] = useState<number | null>(item ? (kind === "district" ? (item.region_id ?? parentId) : (item.district_id ?? parentId)) : parentId);
  const [lat, setLat] = useState("");
  const [lon, setLon] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Ko'chirish uchun ro'yxat: tumanni boshqa viloyatga — faqat respublika admini;
  // maktabni shu viloyatning boshqa tumaniga — respublika va viloyat admini (tuman admini o'z tumanida qoladi).
  const canMove = kind === "district" ? user.role === "republic" : kind === "school" ? user.role === "republic" || user.role === "region" : false;
  const parents = useApi<OrgChildren>(canMove ? (kind === "district" ? orgChildrenPath("republic") : orgChildrenPath("region", regionId)) : null);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const body: OrgInput = { code: code.trim(), name: name.trim() };
    if (kind === "district") body.region_id = parent ?? undefined;
    if (kind === "school") body.district_id = parent ?? undefined;
    if (kind === "school" && !item && (lat.trim() || lon.trim())) {
      const la = Number(lat.replace(",", "."));
      const lo = Number(lon.replace(",", "."));
      if (!Number.isFinite(la) || !Number.isFinite(lo) || !lat.trim() || !lon.trim()) {
        setError("Kenglik va uzunlik ikkalasi ham son bo'lishi kerak (masalan 41,3111 va 69,2797)");
        return;
      }
      body.latitude = la;
      body.longitude = lo;
    }
    setSaving(true);
    try {
      if (item) {
        const r = await updateOrg(kind, item.id, body);
        onDone(r.moved_devices ? `Saqlandi. ${fmtNumber(r.moved_devices)} ta kompyuter ham ko'chirildi` : "Saqlandi");
      } else {
        await createOrg(kind, body);
        onDone(`${capital(text.one)} qo'shildi`);
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const moving = item && parent !== (kind === "district" ? item.region_id : item.district_id);

  return (
    <Sheet
      title={item ? `${capital(text.one)}ni tahrirlash` : text.add}
      onClose={onClose}
      footer={
        <>
          <button type="submit" form="org-form" className="btn" disabled={saving}>
            {saving ? "Saqlanmoqda…" : item ? "Saqlash" : "Qo'shish"}
          </button>
          <button type="button" className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <form id="org-form" className="org-form" onSubmit={submit}>
        <label className="field">
          <span>Nomi</span>
          <input
            required
            minLength={2}
            maxLength={200}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={kind === "region" ? "Andijon viloyati" : kind === "district" ? "Asaka tumani" : "1-son umumta'lim maktabi"}
            autoFocus
          />
        </label>
        <label className="field">
          <span>Kod</span>
          <input required pattern={text.codePattern} value={code} onChange={(e) => setCode(e.target.value)} className="mono" />
          <small className="muted">{text.codeHint}</small>
        </label>

        {canMove && (
          <label className="field">
            <span>{kind === "district" ? "Viloyat" : "Tuman"}</span>
            <select value={parent ?? ""} onChange={(e) => setParent(Number(e.target.value))} required>
              {!parents.data && parent !== null && <option value={parent}>…</option>}
              {parents.data?.items.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
            {moving && (
              <small className="org-warn">
                <Ic name="alert" size="xs" /> {kind === "district" ? "Tuman" : "Maktab"} boshqa joyga ko'chiriladi
                {item.devices ? ` — ${fmtNumber(item.devices)} ta kompyuter ham birga o'tadi` : ""}.
              </small>
            )}
          </label>
        )}

        {kind === "school" && !item && (
          <fieldset className="org-loc">
            <legend>Joylashuv (ixtiyoriy)</legend>
            <label className="field">
              <span>Kenglik</span>
              <input inputMode="decimal" value={lat} onChange={(e) => setLat(e.target.value)} placeholder="41,3111" />
            </label>
            <label className="field">
              <span>Uzunlik</span>
              <input inputMode="decimal" value={lon} onChange={(e) => setLon(e.target.value)} placeholder="69,2797" />
            </label>
            <small className="muted">Keyin xaritada nuqtani bosib ham belgilash mumkin.</small>
          </fieldset>
        )}

        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
      </form>
    </Sheet>
  );
}

// ---------------------------------------------------------------- o'chirish

function ConfirmDelete({ kind, item, onClose, onDone }: { kind: OrgKind; item: OrgItem; onClose: () => void; onDone: (msg: string) => void }) {
  const text = ORG_TEXT[kind];
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Ichida nima borligi — server ham tekshiradi, lekin foydalanuvchi oldindan ko'rsin
  const inside = [
    kind === "region" && item.children ? `${fmtNumber(item.children)} ta tuman` : "",
    kind === "district" && item.schools ? `${fmtNumber(item.schools)} ta maktab` : "",
    item.devices ? `${fmtNumber(item.devices)} ta kompyuter` : "",
    item.users ? `${fmtNumber(item.users)} ta foydalanuvchi` : "",
  ].filter(Boolean);

  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      await deleteOrg(kind, item.id);
      onDone(`«${item.name}» o'chirildi`);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      title={`${capital(text.one)}ni o'chirish`}
      onClose={onClose}
      footer={
        <>
          <button className="btn btn-danger-fill" onClick={remove} disabled={busy || inside.length > 0}>
            {busy ? "O'chirilmoqda…" : "O'chirish"}
          </button>
          <button className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <p>
        <b>«{item.name}»</b> ({item.code}) o'chirilsinmi? Bu amalni qaytarib bo'lmaydi.
      </p>
      {inside.length > 0 && (
        <p className="org-warn">
          <Ic name="alert" size="xs" /> Ichida {inside.join(", ")} bor. Avval ularni boshqa joyga ko'chiring yoki o'chiring — shundan keyingina o'chirish mumkin.
        </p>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </Sheet>
  );
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
