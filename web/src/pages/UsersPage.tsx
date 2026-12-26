import { useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { qs } from "../api/client";
import type { AdminUser, Level, Role, User } from "../api/types";
import { createUser, deleteUser, LEVEL_SCOPE_HINT, resetUserPassword, updateUser, type UserInput } from "../api/users";
import { LEVEL_LABEL } from "../auth/access";
import { useCan, useUser } from "../auth/AuthContext";
import { Card } from "../components/Card";
import { PasswordInput, passwordProblem } from "../components/ChangePassword";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";
import { Kpi, Segmented, Sheet, useToast } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { fmtAgo, fmtDateTime, fmtNumber } from "../lib/format";

/*
 * Foydalanuvchilar: ro'yxat, qo'shish, rol va doira berish, bloklash, parolni tiklash, o'chirish.
 *
 * Har kim faqat o'z doirasidagi foydalanuvchilarni ko'radi (viloyat mas'uli — o'z viloyatidagilarni).
 * Kim kimni boshqara olishini server aytadi (can_manage, rolning can_assign) va har so'rovda qayta tekshiradi:
 * o'zidan kuchli rol berib bo'lmaydi, o'zini tahrirlab bo'lmaydi.
 */

const LEVELS: Level[] = ["republic", "region", "district", "school"];
type StatusFilter = "all" | "active" | "blocked";

export function UsersPage() {
  usePageMeta({ title: "Foydalanuvchilar" });
  const me = useUser();
  const allowed = useCan();
  const users = useApi<AdminUser[]>("/api/users");
  const roles = useApi<Role[]>("/api/roles");
  const [term, setTerm] = useState("");
  const [roleFilter, setRoleFilter] = useState<number | "">("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const [form, setForm] = useState<{ user: AdminUser | null } | null>(null);
  const [resetting, setResetting] = useState<AdminUser | null>(null);
  const [removing, setRemoving] = useState<AdminUser | null>(null);
  const [toast, showToast] = useToast();
  const [busy, setBusy] = useState<number | null>(null);

  const canManage = allowed("users.manage");
  const assignable = (roles.data ?? []).filter((r) => r.can_assign);
  const all = users.data ?? [];

  const items = useMemo(() => {
    const t = term.trim().toLowerCase();
    return all.filter(
      (u) =>
        (!t || u.username.toLowerCase().includes(t) || u.full_name.toLowerCase().includes(t) || scopeText(u).toLowerCase().includes(t)) &&
        (roleFilter === "" || u.role.id === roleFilter) &&
        (status === "all" || (status === "active") === u.is_active),
    );
  }, [all, term, roleFilter, status]);

  const active = all.filter((u) => u.is_active).length;
  const neverLogged = all.filter((u) => u.is_active && !u.last_login_at).length;
  const usedRoles = (roles.data ?? []).filter((r) => all.some((u) => u.role.id === r.id));

  const done = (msg: string) => {
    setForm(null);
    setResetting(null);
    setRemoving(null);
    users.reload();
    roles.reload();
    showToast(msg);
  };

  const toggleActive = async (u: AdminUser) => {
    setBusy(u.id);
    try {
      await updateUser(u.id, { ...inputOf(u), is_active: !u.is_active });
      done(u.is_active ? `${u.username} bloklandi — barcha sessiyalari yopildi` : `${u.username} blokdan chiqarildi`);
    } catch (e) {
      showToast((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  return (
    <>
      <div className="page-head">
        <p>
          {me.level === "republic"
            ? "Tizimdagi barcha foydalanuvchilar."
            : `Sizning doirangizdagi foydalanuvchilar (${LEVEL_LABEL[me.level].toLowerCase()} darajasi va undan pastda).`}{" "}
          Har bir foydalanuvchining roli — u nima qila olishini, doirasi — qaysi hudud ma'lumotlarini ko'rishini belgilaydi.{" "}
          {allowed("users.view", "roles.manage") && <Link to="/roles">Rollar va ruxsatlar →</Link>}
        </p>
      </div>

      <div className="kpis">
        <Kpi icon="users" label="Jami foydalanuvchilar" value={fmtNumber(all.length)} loading={users.loading} />
        <Kpi icon="check" tone="success" label="Faol" value={fmtNumber(active)} note="tizimga kira oladi" loading={users.loading} />
        <Kpi icon="ban" tone="error" label="Bloklangan" value={fmtNumber(all.length - active)} note="kira olmaydi" loading={users.loading} />
        <Kpi
          icon="clock"
          tone="warning"
          label="Hali kirmagan"
          value={fmtNumber(neverLogged)}
          note="faol, lekin bir marta ham kirmagan"
          loading={users.loading}
        />
      </div>

      <Card
        title={`Foydalanuvchilar (${fmtNumber(items.length)}${items.length !== all.length ? ` / ${fmtNumber(all.length)}` : ""})`}
        loading={users.loading}
        error={users.error}
        actions={
          <>
            <input
              type="search"
              placeholder="Ism, login yoki hudud…"
              value={term}
              onChange={(e) => setTerm(e.target.value)}
              aria-label="Qidirish"
              className="org-search"
            />
            <select value={roleFilter} onChange={(e) => setRoleFilter(e.target.value ? Number(e.target.value) : "")} aria-label="Rol bo'yicha">
              <option value="">Barcha rollar</option>
              {usedRoles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            <Segmented<StatusFilter>
              small
              label="Holat"
              value={status}
              onChange={setStatus}
              options={[
                { key: "all", label: "Barchasi" },
                { key: "active", label: "Faol" },
                { key: "blocked", label: "Bloklangan" },
              ]}
            />
            {canManage && (
              <button
                className="btn"
                onClick={() => setForm({ user: null })}
                disabled={!assignable.length}
                title={assignable.length ? undefined : "Siz bera oladigan rol yo'q"}
              >
                <Ic name="plus" size="s" /> Foydalanuvchi qo'shish
              </button>
            )}
          </>
        }
      >
        {items.length === 0 ? (
          <p className="muted empty">{all.length ? "Hech narsa topilmadi" : "Hali foydalanuvchi yo'q"}</p>
        ) : (
          <div className="table-wrap">
            <table className="table users-table">
              <thead>
                <tr>
                  <th>Foydalanuvchi</th>
                  <th>Rol</th>
                  <th>Doira</th>
                  <th>Holat</th>
                  <th>Oxirgi kirish</th>
                  {canManage && <th className="org-actions-h" aria-label="Amallar" />}
                </tr>
              </thead>
              <tbody>
                {items.map((u) => (
                  <tr key={u.id} className={u.is_active ? undefined : "is-blocked"}>
                    <td>
                      <span className="app-cell">
                        <span className="avatar avatar--s" aria-hidden="true">
                          {initials(u.full_name || u.username)}
                        </span>
                        <span>
                          <span className="app-cell__name">
                            {u.full_name}
                            {u.is_self && <span className="chip chip--xs chip--info users-self">Siz</span>}
                          </span>
                          <span className="mono muted">{u.username}</span>
                        </span>
                      </span>
                    </td>
                    <td>
                      <span className={`chip chip--xs role-chip role-chip--${u.level}`}>{u.role.name}</span>
                    </td>
                    <td className="users-scope">
                      <span className="muted small">{LEVEL_LABEL[u.level]}</span>
                      <span>{scopeText(u)}</span>
                    </td>
                    <td>
                      {u.is_active ? (
                        <span className="chip chip--xs chip--success">
                          <Ic name="check" size="xs" /> Faol
                        </span>
                      ) : (
                        <span className="chip chip--xs chip--error">
                          <Ic name="ban" size="xs" /> Bloklangan
                        </span>
                      )}
                    </td>
                    <td title={fmtDateTime(u.last_login_at)}>{u.last_login_at ? fmtAgo(u.last_login_at) : <span className="muted">Hali kirmagan</span>}</td>
                    {canManage && (
                      <td className="org-actions">
                        {u.can_manage ? (
                          <>
                            <button className="icon-btn" title="Tahrirlash" aria-label={`${u.username} — tahrirlash`} onClick={() => setForm({ user: u })}>
                              <Ic name="edit" size="s" />
                            </button>
                            <button className="icon-btn" title="Parolni tiklash" aria-label={`${u.username} — parolni tiklash`} onClick={() => setResetting(u)}>
                              <Ic name="key" size="s" />
                            </button>
                            <button
                              className="icon-btn"
                              title={u.is_active ? "Bloklash" : "Blokdan chiqarish"}
                              aria-label={`${u.username} — ${u.is_active ? "bloklash" : "blokdan chiqarish"}`}
                              disabled={busy === u.id}
                              onClick={() => toggleActive(u)}
                            >
                              <Ic name={u.is_active ? "ban" : "check"} size="s" />
                            </button>
                            <button className="icon-btn" title="O'chirish" aria-label={`${u.username} — o'chirish`} onClick={() => setRemoving(u)}>
                              <Ic name="trash" size="s" />
                            </button>
                          </>
                        ) : (
                          <span
                            className="muted small"
                            title={
                              u.is_self
                                ? "O'z profilingiz — chap pastdagi ismingizni bosing"
                                : "Bu foydalanuvchining roli sizdan kuchli yoki doirangizdan tashqarida"
                            }
                          >
                            {u.is_self ? "Profil orqali" : "Faqat ko'rish"}
                          </span>
                        )}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {form && roles.data && <UserForm me={me} user={form.user} roles={roles.data} onClose={() => setForm(null)} onDone={done} />}
      {resetting && <ResetPassword user={resetting} onClose={() => setResetting(null)} onDone={done} />}
      {removing && (
        <ConfirmDelete user={removing} onClose={() => setRemoving(null)} onDone={done} onBlock={() => (setRemoving(null), toggleActive(removing))} />
      )}
      {toast}
    </>
  );
}

const initials = (s: string) =>
  s
    .split(/\s+/)
    .map((w) => w[0])
    .slice(0, 2)
    .join("")
    .toUpperCase();

function scopeText(u: AdminUser): string {
  if (u.level === "republic") return "Butun respublika";
  return [u.region_name, u.district_name, u.school_name].filter(Boolean).join(" › ");
}

/** Mavjud foydalanuvchining joriy qiymatlari (bloklash/blokdan chiqarishda to'liq yuboriladi). */
function inputOf(u: AdminUser): UserInput {
  return { full_name: u.full_name, role_id: u.role.id, region_id: u.region_id, district_id: u.district_id, school_id: u.school_id, is_active: u.is_active };
}

/** Tasodifiy kuchli parol: 12 belgi, chalkash belgilarsiz (0/O, 1/l/I), harf va raqam albatta bor. */
function randomPassword(): string {
  const letters = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ";
  const digits = "23456789";
  const all = letters + digits;
  const pick = (set: string) => set[crypto.getRandomValues(new Uint32Array(1))[0] % set.length];
  const chars = [pick(letters), pick(digits), ...Array.from({ length: 10 }, () => pick(all))];
  for (let i = chars.length - 1; i > 0; i--) {
    const j = crypto.getRandomValues(new Uint32Array(1))[0] % (i + 1);
    [chars[i], chars[j]] = [chars[j], chars[i]];
  }
  return chars.join("");
}

// ---------------------------------------------------------------- qo'shish / tahrirlash

interface ScopeValue {
  region: number | null;
  district: number | null;
  school: number | null;
}

function UserForm({
  me,
  user,
  roles,
  onClose,
  onDone,
}: {
  me: User;
  user: AdminUser | null;
  roles: Role[];
  onClose: () => void;
  onDone: (msg: string) => void;
}) {
  // Tahrirlashda joriy rol ham ro'yxatda bo'lsin (can_manage bo'lsa u baribir beriladigan rol)
  const options = roles.filter((r) => r.can_assign || r.id === user?.role.id);
  const [username, setUsername] = useState(user?.username ?? "");
  const [fullName, setFullName] = useState(user?.full_name ?? "");
  const [password, setPassword] = useState("");
  const [roleId, setRoleId] = useState<number | null>(user?.role.id ?? (options.length === 1 ? options[0].id : null));
  const [scope, setScope] = useState<ScopeValue>(() => ({
    region: user?.region_id ?? me.region_id ?? null,
    district: user?.district_id ?? me.district_id ?? null,
    school: user?.school_id ?? me.school_id ?? null,
  }));
  const [active, setActive] = useState(user?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [copied, setCopied] = useState(false);

  const role = options.find((r) => r.id === roleId) ?? null;
  const pwProblem = !user && password ? passwordProblem(password, username) : null;
  const usernameOk = /^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$/.test(username.trim());

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!role) return setError("Rolni tanlang");
    const missing = role.level === "region" ? !scope.region : role.level === "district" ? !scope.district : role.level === "school" ? !scope.school : false;
    if (missing) return setError(`${LEVEL_LABEL[role.level]}ni tanlang — «${role.name}» roli shu darajada ishlaydi`);
    const body: UserInput = {
      full_name: fullName.trim(),
      role_id: role.id,
      region_id: role.level === "region" ? scope.region : null,
      district_id: role.level === "district" ? scope.district : null,
      school_id: role.level === "school" ? scope.school : null,
      is_active: active,
    };
    setSaving(true);
    try {
      if (user) {
        await updateUser(user.id, body);
        onDone(`${user.username} saqlandi`);
      } else {
        await createUser({ ...body, username: username.trim(), password });
        onDone(`${username.trim()} qo'shildi — login va parolni unga xavfsiz yo'l bilan bering`);
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const generate = () => {
    setPassword(randomPassword());
    setCopied(false);
  };
  const copy = async () => {
    await navigator.clipboard.writeText(password);
    setCopied(true);
  };

  // Rollar darajasi bo'yicha guruhlanadi — tanlashda qaysi hududni ko'rishi darrov tushunarli
  const grouped = LEVELS.map((l) => ({ level: l, items: options.filter((r) => r.level === l) })).filter((g) => g.items.length);

  return (
    <Sheet
      title={user ? "Foydalanuvchini tahrirlash" : "Yangi foydalanuvchi"}
      onClose={onClose}
      footer={
        <>
          <button type="submit" form="user-form" className="btn" disabled={saving || !role || (!user && (!usernameOk || !!pwProblem || !password))}>
            {saving ? "Saqlanmoqda…" : user ? "Saqlash" : "Qo'shish"}
          </button>
          <button type="button" className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <form id="user-form" className="org-form" onSubmit={submit}>
        <label className="field">
          <span>F.I.Sh.</span>
          <input
            required
            minLength={3}
            maxLength={120}
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="Aliyev Vali Karimovich"
            autoFocus
          />
        </label>

        {user ? (
          <div className="field">
            <span>Login</span>
            <span className="mono users-login">{user.username}</span>
            <small className="muted">Login o'zgarmaydi. Parolni ro'yxatdagi kalit tugmasi bilan tiklash mumkin.</small>
          </div>
        ) : (
          <>
            <label className="field">
              <span>Login</span>
              <input
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="mono"
                autoComplete="off"
                spellCheck={false}
                placeholder="v.aliyev"
                maxLength={32}
              />
              <small className={username && !usernameOk ? "field__error" : "muted"}>
                3–32 belgi: lotin harflari, raqamlar, nuqta, chiziqcha. Katta-kichik harf farqlanmaydi.
              </small>
            </label>
            <div className="field">
              <span>Boshlang'ich parol</span>
              <div className="row" style={{ gap: "0.5rem" }}>
                <PasswordInput value={password} onChange={(v) => (setPassword(v), setCopied(false))} autoComplete="new-password" />
                <button type="button" className="btn-ghost btn-sm" onClick={generate} title="Tasodifiy kuchli parol">
                  <Ic name="refresh" size="s" /> Yaratish
                </button>
                {password && (
                  <button type="button" className="icon-btn" onClick={copy} title="Nusxa olish" aria-label="Parolni nusxalash">
                    <Ic name={copied ? "check" : "copy"} size="s" />
                  </button>
                )}
              </div>
              <small className={pwProblem ? "field__error" : "muted"}>
                {pwProblem ?? "Kamida 8 belgi, harf va raqam bilan. Foydalanuvchi kirgach o'zi almashtira oladi."}
              </small>
            </div>
          </>
        )}

        <label className="field">
          <span>Rol</span>
          <select required value={roleId ?? ""} onChange={(e) => setRoleId(e.target.value ? Number(e.target.value) : null)}>
            <option value="" disabled>
              Rolni tanlang…
            </option>
            {grouped.map((g) => (
              <optgroup key={g.level} label={`${LEVEL_LABEL[g.level]} darajasi`}>
                {g.items.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
          {role && (
            <small className="muted">
              {LEVEL_SCOPE_HINT[role.level]} · {role.permissions.length} ta ruxsat{role.description ? ` — ${role.description}` : ""}
            </small>
          )}
        </label>

        {role && role.level !== "republic" && <ScopePicker me={me} target={role.level} value={scope} onChange={setScope} />}

        <label className="check users-active">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
          <span>Faol — tizimga kira oladi</span>
        </label>
        {user && user.is_active && !active && <small className="org-warn">Bloklansa, foydalanuvchining barcha ochiq sessiyalari darhol yopiladi.</small>}

        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
      </form>
    </Sheet>
  );
}

/**
 * Doira tanlash: tanlovchining o'z darajasidan rol darajasigacha zanjir.
 * Masalan, viloyat mas'uli maktab foydalanuvchisi qo'shsa — viloyati qat'iy, tuman va maktab tanlanadi.
 */
function ScopePicker({ me, target, value, onChange }: { me: User; target: Level; value: ScopeValue; onChange: (v: ScopeValue) => void }) {
  const from = LEVELS.indexOf(me.level);
  const to = LEVELS.indexOf(target);
  const steps = LEVELS.slice(from + 1, to + 1) as Exclude<Level, "republic">[];
  const own = useApi<{ name: string }>(from === to ? "/api/hierarchy/node" : null);

  // Rol darajasi tanlovchiniki bilan bir xil — o'z hududi (masalan, viloyat mas'uli o'z viloyatiga yana bir mas'ul qo'shadi)
  if (from === to) {
    return (
      <div className="field">
        <span>{LEVEL_LABEL[target]}</span>
        <span className="users-login">{own.data?.name ?? "…"}</span>
        <small className="muted">Siz faqat o'z doirangizga biriktira olasiz.</small>
      </div>
    );
  }

  const key: Record<Level, keyof ScopeValue | null> = { republic: null, region: "region", district: "district", school: "school" };
  return (
    <>
      {steps.map((lvl, i) => {
        const parentLevel: Level = i === 0 ? me.level : steps[i - 1];
        const parentId = parentLevel === "republic" ? 0 : value[key[parentLevel]!];
        return (
          <ScopeSelect
            key={lvl}
            level={lvl}
            parentLevel={parentLevel}
            parentId={parentId}
            value={value[key[lvl]!]}
            onChange={(id) => {
              // Yuqori tugun almashsa, pastdagi tanlovlar tozalanadi
              const next = { ...value, [key[lvl]!]: id };
              for (const below of LEVELS.slice(LEVELS.indexOf(lvl) + 1)) next[key[below]!] = null;
              onChange(next);
            }}
          />
        );
      })}
    </>
  );
}

function ScopeSelect({
  level,
  parentLevel,
  parentId,
  value,
  onChange,
}: {
  level: Level;
  parentLevel: Level;
  parentId: number | null;
  value: number | null;
  onChange: (id: number | null) => void;
}) {
  const ready = parentLevel === "republic" || !!parentId;
  const list = useApi<{ items: { id: number; name: string }[] }>(
    ready ? `/api/hierarchy/children${qs({ level: parentLevel, id: parentLevel === "republic" ? undefined : parentId })}` : null,
  );
  const label = LEVEL_LABEL[level];
  return (
    <label className="field">
      <span>{label}</span>
      <select required value={value ?? ""} onChange={(e) => onChange(e.target.value ? Number(e.target.value) : null)} disabled={!ready}>
        <option value="" disabled>
          {!ready ? `Avval yuqoridagini tanlang` : list.loading ? "Yuklanmoqda…" : `${label}ni tanlang…`}
        </option>
        {list.data?.items.map((x) => (
          <option key={x.id} value={x.id}>
            {x.name}
          </option>
        ))}
      </select>
      {list.error && <small className="field__error">{list.error}</small>}
      {list.data && !list.data.items.length && <small className="muted">Bu yerda hali {label.toLowerCase()} yo'q</small>}
    </label>
  );
}

// ---------------------------------------------------------------- parolni tiklash

function ResetPassword({ user, onClose, onDone }: { user: AdminUser; onClose: () => void; onDone: (msg: string) => void }) {
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [copied, setCopied] = useState(false);
  const problem = password ? passwordProblem(password, user.username) : null;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      await resetUserPassword(user.id, password);
      onDone(`${user.username} paroli yangilandi — eski sessiyalari yopildi`);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      title="Parolni tiklash"
      onClose={onClose}
      footer={
        <>
          <button type="submit" form="reset-form" className="btn" disabled={saving || !password || !!problem}>
            {saving ? "Saqlanmoqda…" : "Yangi parolni o'rnatish"}
          </button>
          <button type="button" className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <p>
        <b>{user.full_name}</b> (<span className="mono">{user.username}</span>) uchun yangi parol. Foydalanuvchining barcha ochiq sessiyalari yopiladi.
      </p>
      <form id="reset-form" className="org-form" onSubmit={submit}>
        <div className="field">
          <span>Yangi parol</span>
          <div className="row" style={{ gap: "0.5rem" }}>
            <PasswordInput value={password} onChange={(v) => (setPassword(v), setCopied(false))} autoComplete="new-password" autoFocus />
            <button type="button" className="btn-ghost btn-sm" onClick={() => (setPassword(randomPassword()), setCopied(false))}>
              <Ic name="refresh" size="s" /> Yaratish
            </button>
            {password && (
              <button
                type="button"
                className="icon-btn"
                onClick={async () => (await navigator.clipboard.writeText(password), setCopied(true))}
                title="Nusxa olish"
                aria-label="Parolni nusxalash"
              >
                <Ic name={copied ? "check" : "copy"} size="s" />
              </button>
            )}
          </div>
          <small className={problem ? "field__error" : "muted"}>{problem ?? "Kamida 8 belgi, harf va raqam bilan"}</small>
        </div>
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

function ConfirmDelete({ user, onClose, onDone, onBlock }: { user: AdminUser; onClose: () => void; onDone: (msg: string) => void; onBlock: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      await deleteUser(user.id);
      onDone(`${user.username} o'chirildi`);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      title="Foydalanuvchini o'chirish"
      onClose={onClose}
      footer={
        <>
          <button className="btn btn-danger-fill" onClick={remove} disabled={busy}>
            {busy ? "O'chirilmoqda…" : "O'chirish"}
          </button>
          {user.is_active && (
            <button className="btn-tonal" onClick={onBlock}>
              <Ic name="ban" size="s" /> O'rniga bloklash
            </button>
          )}
          <button className="btn-ghost" onClick={onClose}>
            Bekor qilish
          </button>
        </>
      }
    >
      <p>
        <b>{user.full_name}</b> (<span className="mono">{user.username}</span>) butunlay o'chirilsinmi? Bu amalni qaytarib bo'lmaydi.
      </p>
      <p className="muted small">
        Vaqtincha kirishni to'xtatish kerak bo'lsa, bloklash yaxshiroq: hisob va tarix saqlanadi, keyin blokdan chiqarish mumkin. Foydalanuvchi tarixda qayd
        etilgan bo'lsa (masalan, agentni o'chirish kodi bergan), uni faqat bloklash mumkin.
      </p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </Sheet>
  );
}
