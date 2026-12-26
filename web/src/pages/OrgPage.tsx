import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { qs } from "../api/client";
import { ORG_TEXT, deleteOrg, type OrgChildren, type OrgItem, type OrgKind } from "../api/org";
import type { Level, NodeInfo } from "../api/types";
import { useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Sheet, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { fmtNumber } from "../lib/format";
import { byName } from "../lib/text";
import { OrgForm, type OrgSaved } from "./OrgForm";

/*
 * Tuzilmani boshqarish: viloyat → tuman → maktab qo'shish, tahrirlash, o'chirish.
 *
 * Sahifa "Hududlar" kabi pog'onama-pog'ona ishlaydi (URL: ?level=region&id=8): har pog'onada
 * shu tugunning bolalari jadvali. Nomini bosish — ichkariga kirish. Qo'shish va tahrirlash — OrgForm:
 * u yerda viloyat va tuman ham tanlanadi, shuning uchun maktabni istalgan pog'onadan turib qo'shsa bo'ladi.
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
  const nodeId = path.at(-1)?.id ?? null; // ochiq turgan viloyat yoki tuman (respublika — null)
  const [fresh, setFresh] = useState<number | null>(null); // hozirgina saqlangan qator — jadvalda ajratiladi
  const freshRow = useRef<HTMLTableRowElement>(null);

  usePageMeta({
    title: node.data ? (node.data.level === "republic" ? "Tuzilmani boshqarish" : node.data.name) : "Tuzilmani boshqarish",
    crumbs: path.slice(0, -1).map((p) => ({ label: p.name, to: `/org${qs({ level: p.level, id: p.id })}` })),
  });

  const items = useMemo(() => {
    const t = term.trim().toLowerCase();
    const all = [...(list.data?.items ?? [])].sort(byName);
    return t ? all.filter((x) => x.name.toLowerCase().includes(t) || x.code.toLowerCase().includes(t)) : all;
  }, [list.data, term]);

  const open = (x: OrgItem) => kind !== "school" && setParams({ level: kind!, id: String(x.id) });
  const removed = (msg: string) => {
    setRemoving(null);
    list.reload();
    showToast(msg);
  };
  const saved = (r: OrgSaved) => {
    const here = r.kind === kind && r.parentId === nodeId;
    if (here) {
      setTerm(""); // qidiruv yangi qatorni yashirib qo'ymasin
      setFresh(r.id);
    }
    list.reload();
    if (r.close) {
      setForm(null);
      showToast(here || !r.parentName ? r.message : `${r.message} — ${r.parentName}`);
    }
  };

  // Saqlangan qator jadvalda paydo bo'lgach — ko'rinadigan joyga olib kelamiz, belgi 4 soniyadan keyin o'chadi
  const freshShown = fresh !== null && items.some((x) => x.id === fresh);
  useEffect(() => {
    if (!freshShown) return;
    freshRow.current?.scrollIntoView({ block: "center", behavior: "smooth" });
    const t = window.setTimeout(() => setFresh(null), 4000);
    return () => window.clearTimeout(t);
  }, [freshShown, fresh]);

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
          {kind === "district" && "Tumanlar ro'yxati. Tumanni bosing — uning maktablari ochiladi."}
          {kind === "school" && "Maktablar ro'yxati. Maktabni boshqa tumanga ko'chirsangiz, kompyuterlari ham birga o'tadi."}
          {!canManage && list.data && " Sizda faqat ko'rish huquqi bor."}
        </p>
      </div>

      <Card
        title={text ? `${text.many} (${fmtNumber(list.data?.items.length ?? 0)})` : "Yuklanmoqda…"}
        loading={list.loading}
        error={list.error}
        actions={
          <>
            <input
              type="search"
              placeholder="Nomi yoki kodi…"
              value={term}
              onChange={(e) => setTerm(e.target.value)}
              aria-label="Qidirish"
              className="org-search"
            />
            {canManage && text && (
              <button className="btn" onClick={() => setForm({ item: null })}>
                <Ic name="plus" size="s" /> Qo'shish
              </button>
            )}
          </>
        }
      >
        {items.length === 0 && term ? (
          <p className="muted empty">«{term}» bo'yicha hech narsa topilmadi</p>
        ) : items.length === 0 && text ? (
          <div className="empty-state">
            <span className="empty-state__icon">
              <Ic name={kind === "school" ? "school" : kind === "district" ? "pin" : "map"} />
            </span>
            <h3>Hali {text.one} qo'shilmagan</h3>
            {canManage && (
              <>
                <p className="muted">
                  {kind === "school"
                    ? "Maktab raqamini yozing — nomi va kodi taklif qilinadi."
                    : `Rasmiy ro'yxatdan tanlang — ${kind === "district" ? "SOATO kodi" : "kodi"} o'zi to'ladi.`}
                </p>
                <button className="btn" onClick={() => setForm({ item: null })}>
                  <Ic name="plus" size="s" /> {text.add}
                </button>
              </>
            )}
          </div>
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
                  <tr
                    key={x.id}
                    ref={x.id === fresh ? freshRow : undefined}
                    className={[kind !== "school" ? "is-clickable" : "", x.id === fresh ? "is-fresh" : ""].filter(Boolean).join(" ") || undefined}
                    onClick={() => open(x)}
                  >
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
                        <Link
                          to={`/map${qs({ level: "school", id: x.id })}`}
                          onClick={(e) => e.stopPropagation()}
                          className={x.latitude != null ? "chip chip--success" : "chip"}
                        >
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
          path={path}
          onClose={() => {
            setForm(null);
            list.reload();
          }}
          onSaved={saved}
        />
      )}
      {removing && kind && <ConfirmDelete kind={kind} item={removing} onClose={() => setRemoving(null)} onDone={removed} />}
      {toast}
    </>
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
          <Ic name="alert" size="xs" /> Ichida {inside.join(", ")} bor. Avval ularni boshqa joyga ko'chiring yoki o'chiring — shundan keyingina o'chirish
          mumkin.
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
