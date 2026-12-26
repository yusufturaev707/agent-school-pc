import { Fragment, useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import type { Level, Permission, PermissionInfo, Role, User } from "../api/types";
import { createRole, deleteRole, LEVEL_SCOPE_HINT, updateRole } from "../api/users";
import { LEVEL_LABEL } from "../auth/access";
import { useAuth, useCan, useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Sheet, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { fmtNumber } from "../lib/format";

/*
 * Rollar va ruxsatlar.
 *
 * Rol = nomi + darajasi (qaysi hudud ma'lumotlarini ko'radi) + ruxsatlar (nima qila oladi).
 * Matritsada qatorlar — ruxsatlar, ustunlar — rollar. Katakni bosish ruxsatni beradi yoki oladi;
 * bog'liq ruxsatlar avtomatik hisobga olinadi (masalan, "buyruq yuborish" berilsa "kompyuterlarni ko'rish" ham beriladi,
 * "kompyuterlarni ko'rish" olinsa — unga tayanadiganlari ham olinadi). Server xuddi shu qoidalarni qayta tekshiradi.
 *
 * Tizim administratori roli har doim barcha ruxsatlarga ega va qulflangan. Hech kim o'z rolini va
 * o'zida yo'q ruxsatni o'zgartira olmaydi.
 */

const LEVELS: Level[] = ["republic", "region", "district", "school"];

type Drafts = Record<number, Permission[]>;

export function RolesPage() {
  usePageMeta({ title: "Rollar va ruxsatlar" });
  const me = useUser();
  const allowed = useCan();
  const { reload: reloadMe } = useAuth();
  const roles = useApi<Role[]>("/api/roles");
  const catalog = useApi<PermissionInfo[]>("/api/permissions");
  const [drafts, setDrafts] = useState<Drafts>({});
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [form, setForm] = useState<{ role: Role | null } | null>(null);
  const [removing, setRemoving] = useState<Role | null>(null);
  const [toast, showToast] = useToast();

  const canManageRoles = allowed("roles.manage") && me.level === "republic";
  const perms = catalog.data ?? [];
  const list = roles.data ?? [];
  const groups = useMemo(() => groupBy(perms), [perms]);
  const dirty = list.filter((r) => drafts[r.id] && !samePerms(drafts[r.id], r.permissions));

  const toggle = (role: Role, p: PermissionInfo) =>
    setDrafts((d) => {
      const cur = d[role.id] ?? role.permissions;
      return { ...d, [role.id]: cur.includes(p.code) ? withoutPerm(cur, p.code, perms) : withPerm(cur, p.code, perms) };
    });

  const save = async () => {
    setSaving(true);
    setSaveError(null);
    const failed: string[] = [];
    for (const r of dirty) {
      try {
        await updateRole(r.id, { name: r.name, description: r.description, level: r.level, permissions: drafts[r.id] });
      } catch (e) {
        failed.push(`«${r.name}»: ${(e as Error).message}`);
      }
    }
    setSaving(false);
    if (failed.length) setSaveError(failed.join("\n"));
    else showToast(`${dirty.length} ta rol saqlandi — foydalanuvchilarda darhol kuchga kiradi`);
    setDrafts({});
    roles.reload();
    reloadMe().catch(() => {});
  };

  const done = (msg: string) => {
    setForm(null);
    setRemoving(null);
    roles.reload();
    showToast(msg);
  };

  return (
    <>
      <div className="page-head">
        <p>
          <b>Daraja</b> — foydalanuvchi qaysi hudud ma'lumotlarini ko'rishi (respublika, viloyat, tuman yoki maktab). <b>Ruxsatlar</b> — u nima qila olishi.
          Foydalanuvchi faqat o'ziga biriktirilgan hudud doirasida ishlaydi: viloyat mas'uli boshqa viloyat kompyuterlarini, xaritadagi nuqtalarini va
          hodisalarini ko'rmaydi.{" "}
          {canManageRoles
            ? "Katakni bosib ruxsat bering yoki oling, keyin «Saqlash»ni bosing."
            : "Rollarni faqat tizim administratori o'zgartiradi — bu yerda ular nimaga ruxsat berishini ko'rasiz."}{" "}
          {allowed("users.view") && <Link to="/users">Foydalanuvchilar →</Link>}
        </p>
      </div>

      <div className="roles-grid">
        {list.map((r) => (
          <RoleCard key={r.id} role={r} me={me} canManage={canManageRoles} onEdit={() => setForm({ role: r })} onDelete={() => setRemoving(r)} />
        ))}
        {canManageRoles && (
          <button className="card roles-add" onClick={() => setForm({ role: null })}>
            <Ic name="plus" />
            <b>Yangi rol</b>
            <span className="muted small">Masalan, faqat ko'ruvchi kuzatuvchi yoki texnik xodim</span>
          </button>
        )}
      </div>

      <Card
        title="Ruxsatlar matritsasi"
        subtitle={
          canManageRoles ? "✓ — ruxsat berilgan. Qulf — o'zgartirib bo'lmaydi (administrator roli, o'z rolingiz yoki sizda yo'q ruxsat)" : "✓ — ruxsat berilgan"
        }
        loading={roles.loading || catalog.loading}
        error={roles.error ?? catalog.error}
      >
        <div className="table-wrap rbac-wrap">
          <table className="table rbac">
            <thead>
              <tr>
                <th className="rbac__perm">Ruxsat</th>
                {list.map((r) => (
                  <th key={r.id} className={drafts[r.id] && !samePerms(drafts[r.id], r.permissions) ? "rbac__role is-dirty" : "rbac__role"}>
                    <span className="rbac__role-name">{r.name}</span>
                    <span className={`chip chip--xs role-chip role-chip--${r.level}`}>{LEVEL_LABEL[r.level]}</span>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {groups.map(([group, items]) => (
                <Fragment key={group}>
                  <tr className="rbac__group">
                    <td colSpan={list.length + 1}>{group}</td>
                  </tr>
                  {items.map((p) => (
                    <tr key={p.code}>
                      <td className="rbac__perm">
                        <span className="rbac__label">{p.label}</span>
                        <span className="rbac__desc">{p.description}</span>
                        <span className="rbac__tags">
                          {p.republic_only && <span className="chip chip--xs chip--warning">Faqat respublika darajasi</span>}
                          {!!p.requires?.length && (
                            <span className="chip chip--xs">Talab qiladi: {p.requires.map((q) => perms.find((x) => x.code === q)?.label ?? q).join(", ")}</span>
                          )}
                        </span>
                      </td>
                      {list.map((r) => {
                        const cur = drafts[r.id] ?? r.permissions;
                        const on = cur.includes(p.code);
                        const changed = on !== r.permissions.includes(p.code);
                        const lock = cellLock(r, p, me, canManageRoles);
                        return (
                          <td key={r.id} className={changed ? "rbac__cell is-changed" : "rbac__cell"}>
                            {lock === null ? (
                              <button
                                type="button"
                                className={on ? "rbac__box is-on" : "rbac__box"}
                                role="checkbox"
                                aria-checked={on}
                                aria-label={`${r.name}: ${p.label}`}
                                title={on ? "Ruxsatni olish" : "Ruxsat berish"}
                                onClick={() => toggle(r, p)}
                              >
                                {on && <Ic name="check" size="xs" />}
                              </button>
                            ) : (
                              <span className={on ? "rbac__mark is-on" : "rbac__mark"} title={lock || undefined} aria-label={on ? "Berilgan" : "Berilmagan"}>
                                {on ? <Ic name="check" size="xs" /> : "—"}
                              </span>
                            )}
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      {(dirty.length > 0 || saveError) && (
        <div className="rbac-bar" role="region" aria-label="Saqlanmagan o'zgarishlar">
          {saveError ? (
            <span className="error" style={{ whiteSpace: "pre-line" }}>
              {saveError}
            </span>
          ) : (
            <span>
              <b>{dirty.length} ta rolda</b> saqlanmagan o'zgarish: {dirty.map((r) => r.name).join(", ")}
            </span>
          )}
          <span className="row" style={{ gap: "0.5rem" }}>
            {dirty.length > 0 && (
              <button className="btn" onClick={save} disabled={saving}>
                {saving ? "Saqlanmoqda…" : "Saqlash"}
              </button>
            )}
            <button
              className="btn-ghost"
              onClick={() => {
                setDrafts({});
                setSaveError(null);
              }}
              disabled={saving}
            >
              {dirty.length > 0 ? "Bekor qilish" : "Yopish"}
            </button>
          </span>
        </div>
      )}

      {form && <RoleForm role={form.role} roles={list} perms={perms} me={me} onClose={() => setForm(null)} onDone={done} />}
      {removing && <ConfirmDelete role={removing} onClose={() => setRemoving(null)} onDone={done} />}
      {toast}
    </>
  );
}

/** Katak nega qulflangan (null — o'zgartirish mumkin, "" — shunchaki ko'rish rejimi). */
function cellLock(r: Role, p: PermissionInfo, me: User, canManage: boolean): string | null {
  if (!canManage) return "";
  if (r.perms_locked) return "Tizim administratori har doim barcha ruxsatlarga ega";
  if (r.id === me.role.id) return "O'z rolingiz ruxsatlarini o'zgartira olmaysiz";
  if (!r.can_edit) return "Bu rolda sizda yo'q ruxsatlar bor — uni o'zgartira olmaysiz";
  if (p.republic_only && r.level !== "republic") return "Bu ruxsat faqat respublika darajasidagi rolga beriladi";
  if (!me.permissions.includes(p.code)) return "Sizda bu ruxsat yo'q — uni boshqaga bera olmaysiz";
  return null;
}

function RoleCard({ role: r, me, canManage, onEdit, onDelete }: { role: Role; me: User; canManage: boolean; onEdit: () => void; onDelete: () => void }) {
  const deletable = canManage && !r.is_system && r.users_count === 0 && r.id !== me.role.id;
  return (
    <section className={`card role-card role-card--${r.level}`}>
      <div className="role-card__head">
        <span className={`role-card__icon role-chip--${r.level}`}>
          <Ic
            name={r.perms_locked ? "shield" : r.level === "republic" ? "globe" : r.level === "region" ? "map" : r.level === "district" ? "pin" : "school"}
            size="s"
          />
        </span>
        <div className="role-card__title">
          <b>{r.name}</b>
          <span className="muted small">
            {LEVEL_LABEL[r.level]} darajasi · {LEVEL_SCOPE_HINT[r.level].toLowerCase()}
          </span>
        </div>
        {canManage && (
          <span className="role-card__actions">
            <button className="icon-btn" title="Nomi va tavsifini tahrirlash" aria-label={`${r.name} — tahrirlash`} onClick={onEdit}>
              <Ic name="edit" size="s" />
            </button>
            {deletable && (
              <button className="icon-btn" title="O'chirish" aria-label={`${r.name} — o'chirish`} onClick={onDelete}>
                <Ic name="trash" size="s" />
              </button>
            )}
          </span>
        )}
      </div>
      {r.description && <p className="role-card__desc">{r.description}</p>}
      <div className="role-card__chips">
        <span className="chip chip--xs chip--info">
          <Ic name="key" size="xs" /> {r.permissions.length} ta ruxsat
        </span>
        {r.users_count !== null && (
          <span className="chip chip--xs" title={`${fmtNumber(r.active_users_count ?? 0)} tasi faol`}>
            <Ic name="users" size="xs" /> {fmtNumber(r.users_count)} foydalanuvchi
          </span>
        )}
        {r.is_system ? <span className="chip chip--xs">Tizim roli</span> : <span className="chip chip--xs chip--success">Qo'shimcha rol</span>}
        {r.perms_locked && (
          <span className="chip chip--xs chip--warning">
            <Ic name="lock" size="xs" /> Qulflangan
          </span>
        )}
        {r.id === me.role.id && <span className="chip chip--xs chip--info">Sizning rolingiz</span>}
      </div>
    </section>
  );
}

// ---------------------------------------------------------------- yangi rol / tahrirlash

function RoleForm({
  role,
  roles,
  perms,
  me,
  onClose,
  onDone,
}: {
  role: Role | null;
  roles: Role[];
  perms: PermissionInfo[];
  me: User;
  onClose: () => void;
  onDone: (msg: string) => void;
}) {
  const [name, setName] = useState(role?.name ?? "");
  const [description, setDescription] = useState(role?.description ?? "");
  const [level, setLevel] = useState<Level>(role?.level ?? "school");
  const [selected, setSelected] = useState<Permission[]>(role?.permissions ?? []);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Daraja faqat yangi rolda, yoki qo'shimcha rolda foydalanuvchisi bo'lmasa o'zgaradi
  const levelLocked = !!role && (role.is_system || (role.users_count ?? 1) > 0);
  // Mavjud rol ruxsatlari matritsada tahrirlanadi; bu forma — nomi/tavsifi (va yangi rolda ruxsatlar)
  const editPerms = !role;

  const changeLevel = (l: Level) => {
    setLevel(l);
    // Respublikaga xos ruxsatlar quyi darajada bo'lmaydi — ularni va ularga tayanadiganlarni olib tashlaymiz
    if (l !== "republic") setSelected((cur) => perms.filter((p) => p.republic_only).reduce((acc, p) => withoutPerm(acc, p.code, perms), cur));
  };

  const fromTemplate = (id: number) => {
    const t = roles.find((r) => r.id === id);
    if (!t) return;
    // Shu darajada berib bo'lmaydigan yoki sizda yo'q ruxsatlar (va ularga tayanadiganlar) tushib qoladi
    const ok = (p: Permission) => me.permissions.includes(p) && (level === "republic" || !perms.find((x) => x.code === p)?.republic_only);
    setSelected(t.permissions.filter((p) => !ok(p)).reduce((acc, p) => withoutPerm(acc, p, perms), t.permissions));
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      if (role) {
        // Ruxsatlar yuborilmasa ham server ularni saqlab qoladi faqat administrator rolida — shuning uchun hozirgisini yuboramiz
        await updateRole(role.id, { name: name.trim(), description: description.trim(), level, permissions: role.permissions });
        onDone(`«${name.trim()}» saqlandi`);
      } else {
        await createRole({ name: name.trim(), description: description.trim(), level, permissions: selected });
        onDone(`«${name.trim()}» roli yaratildi — endi uni foydalanuvchilarga berish mumkin`);
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      title={role ? "Rolni tahrirlash" : "Yangi rol"}
      onClose={onClose}
      footer={
        <>
          <button type="submit" form="role-form" className="btn" disabled={saving}>
            {saving ? "Saqlanmoqda…" : role ? "Saqlash" : "Yaratish"}
          </button>
          <button type="button" className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <form id="role-form" className="org-form" onSubmit={submit}>
        <label className="field">
          <span>Nomi</span>
          <input required minLength={3} maxLength={60} value={name} onChange={(e) => setName(e.target.value)} placeholder="Tuman kuzatuvchisi" autoFocus />
        </label>
        <label className="field">
          <span>Tavsif</span>
          <textarea rows={2} maxLength={300} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Kim uchun va nima qila oladi" />
        </label>
        <label className="field">
          <span>Daraja — qaysi hudud ma'lumotlarini ko'radi</span>
          <select value={level} onChange={(e) => changeLevel(e.target.value as Level)} disabled={levelLocked}>
            {LEVELS.map((l) => (
              <option key={l} value={l}>
                {LEVEL_LABEL[l]} — {LEVEL_SCOPE_HINT[l].toLowerCase()}
              </option>
            ))}
          </select>
          {levelLocked && (
            <small className="muted">
              {role?.is_system ? "Tizim rolining darajasi o'zgarmaydi." : "Rolda foydalanuvchilar bor — darajasini o'zgartirib bo'lmaydi."}
            </small>
          )}
        </label>

        {editPerms ? (
          <>
            <label className="field">
              <span>Andoza (ixtiyoriy)</span>
              <select value="" onChange={(e) => e.target.value && fromTemplate(Number(e.target.value))}>
                <option value="">Ruxsatlarni boshqa roldan nusxalash…</option>
                {roles
                  .filter((r) => !r.perms_locked)
                  .map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
              </select>
            </label>
            <PermissionChecklist perms={perms} level={level} me={me} value={selected} onChange={setSelected} />
          </>
        ) : (
          <p className="muted small">Ruxsatlarni «Ruxsatlar matritsasi»da o'zgartiring: rol ustunidagi kataklarni bosing va «Saqlash»ni bosing.</p>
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

function PermissionChecklist({
  perms,
  level,
  me,
  value,
  onChange,
}: {
  perms: PermissionInfo[];
  level: Level;
  me: User;
  value: Permission[];
  onChange: (v: Permission[]) => void;
}) {
  return (
    <div className="perm-list">
      <div className="row-between">
        <b>Ruxsatlar ({value.length})</b>
      </div>
      {groupBy(perms).map(([group, items]) => (
        <fieldset key={group} className="perm-group">
          <legend>{group}</legend>
          {items.map((p) => {
            const lock =
              p.republic_only && level !== "republic"
                ? "Faqat respublika darajasidagi rolga"
                : !me.permissions.includes(p.code)
                  ? "Sizda bu ruxsat yo'q"
                  : null;
            const on = value.includes(p.code);
            return (
              <label key={p.code} className={lock ? "check perm-item is-locked" : "check perm-item"} title={lock ?? p.description}>
                <input
                  type="checkbox"
                  checked={on}
                  disabled={!!lock}
                  onChange={() => onChange(on ? withoutPerm(value, p.code, perms) : withPerm(value, p.code, perms))}
                />
                <span>
                  {p.label}
                  <small>{lock ?? p.description}</small>
                </span>
              </label>
            );
          })}
        </fieldset>
      ))}
    </div>
  );
}

function ConfirmDelete({ role, onClose, onDone }: { role: Role; onClose: () => void; onDone: (msg: string) => void }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      await deleteRole(role.id);
      onDone(`«${role.name}» roli o'chirildi`);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      title="Rolni o'chirish"
      onClose={onClose}
      footer={
        <>
          <button className="btn btn-danger-fill" onClick={remove} disabled={busy}>
            {busy ? "O'chirilmoqda…" : "O'chirish"}
          </button>
          <button className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <p>
        <b>«{role.name}»</b> roli o'chirilsinmi? Unda foydalanuvchi yo'q. Bu amalni qaytarib bo'lmaydi.
      </p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </Sheet>
  );
}

// ---------------------------------------------------------------- ruxsatlar bog'liqligi

function groupBy(perms: PermissionInfo[]): [string, PermissionInfo[]][] {
  const out: [string, PermissionInfo[]][] = [];
  for (const p of perms) {
    const g = out.find(([name]) => name === p.group);
    if (g) g[1].push(p);
    else out.push([p.group, [p]]);
  }
  return out;
}

/** Ruxsat va u talab qiladigan barcha ruxsatlarni qo'shadi (katalog tartibida). */
function withPerm(cur: Permission[], code: Permission, perms: PermissionInfo[]): Permission[] {
  const set = new Set(cur);
  const add = (c: Permission) => {
    if (set.has(c)) return;
    set.add(c);
    perms.find((p) => p.code === c)?.requires?.forEach(add);
  };
  add(code);
  return perms.map((p) => p.code).filter((c) => set.has(c));
}

/** Ruxsatni va unga tayanadigan barcha ruxsatlarni olib tashlaydi. */
function withoutPerm(cur: Permission[], code: Permission, perms: PermissionInfo[]): Permission[] {
  const set = new Set(cur);
  const remove = (c: Permission) => {
    if (!set.delete(c)) return;
    perms.filter((p) => p.requires?.includes(c)).forEach((p) => remove(p.code));
  };
  remove(code);
  return perms.map((p) => p.code).filter((c) => set.has(c));
}

function samePerms(a: Permission[], b: Permission[]): boolean {
  return a.length === b.length && a.every((p) => b.includes(p));
}
