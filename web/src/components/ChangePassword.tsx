import { useState, type FormEvent } from "react";
import { api } from "../api/client";
import type { NodeInfo } from "../api/types";
import { LEVEL_LABEL } from "../auth/access";
import { useAuth, useUser } from "../auth/AuthContext";
import { Ic } from "./Icon";
import { Sheet } from "./ui";
import { useApi } from "../hooks/useApi";

/** Parol talablari (server: api/users.go validatePassword bilan bir xil). */
export function passwordProblem(p: string, username: string): string | null {
  if ([...p].length < 8) return "Kamida 8 belgi";
  if (new TextEncoder().encode(p).length > 72) return "Juda uzun (ko'pi bilan 72 bayt)";
  if (!/\p{L}/u.test(p) || !/\p{Nd}/u.test(p)) return "Kamida bitta harf va bitta raqam";
  if (p.toLowerCase() === username.toLowerCase()) return "Login bilan bir xil bo'lmasin";
  return null;
}

/** Parol maydoni: ko'rsatish/yashirish tugmasi bilan. */
export function PasswordInput(props: { value: string; onChange: (v: string) => void; autoComplete: string; autoFocus?: boolean; id?: string }) {
  const [shown, setShown] = useState(false);
  return (
    <span className="pw-input">
      <input
        id={props.id}
        type={shown ? "text" : "password"}
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        autoComplete={props.autoComplete}
        autoFocus={props.autoFocus}
        required
        maxLength={128}
      />
      <button
        type="button"
        className="icon-btn"
        onClick={() => setShown((v) => !v)}
        aria-label={shown ? "Parolni yashirish" : "Parolni ko'rsatish"}
        title={shown ? "Yashirish" : "Ko'rsatish"}
      >
        <Ic name={shown ? "eyeOff" : "eye"} size="s" />
      </button>
    </span>
  );
}

/** Profil: o'z parolini almashtirish. Boshqa qurilmalardagi sessiyalar yopiladi. */
export function ChangePasswordSheet({ onClose }: { onClose: () => void }) {
  const user = useUser();
  const { replaceToken } = useAuth();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [done, setDone] = useState(false);
  const node = useApi<NodeInfo>("/api/hierarchy/node");
  const where = node.data?.path.filter((p) => p.level !== "republic").map((p) => p.name);

  const problem = next ? passwordProblem(next, user.username) : null;
  const mismatch = repeat !== "" && repeat !== next;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (problem || mismatch) return;
    setSaving(true);
    try {
      const r = await api<{ access_token: string }>("/api/auth/password", { method: "PUT", body: { current_password: current, new_password: next } });
      replaceToken(r.access_token);
      setDone(true);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      title="Profil"
      onClose={onClose}
      footer={
        done ? (
          <button className="btn" onClick={onClose}>
            Yopish
          </button>
        ) : (
          <>
            <button type="submit" form="pw-form" className="btn" disabled={saving || !!problem || mismatch || !current || !next || !repeat}>
              {saving ? "Saqlanmoqda…" : "Parolni almashtirish"}
            </button>
            <button type="button" className="btn-ghost" onClick={onClose}>
              Bekor qilish
            </button>
          </>
        )
      }
    >
      <dl className="profile-kv">
        <dt>F.I.Sh.</dt>
        <dd>{user.full_name || "—"}</dd>
        <dt>Login</dt>
        <dd className="mono">{user.username}</dd>
        <dt>Rol</dt>
        <dd>{user.role.name}</dd>
        <dt>Ko'rish doirasi</dt>
        <dd>
          {LEVEL_LABEL[user.level]} darajasi
          {where?.length ? <span className="muted small profile-kv__path">{where.join(" › ")}</span> : null}
        </dd>
      </dl>

      {done ? (
        <p className="notice row" role="status" style={{ gap: "0.5rem" }}>
          <Ic name="check" size="s" /> Parol almashtirildi. Boshqa qurilmalardagi sessiyalar yopildi — u yerda qayta kirish kerak bo'ladi.
        </p>
      ) : (
        <form id="pw-form" className="org-form" onSubmit={submit}>
          <h3 className="sheet__subtitle">Parolni almashtirish</h3>
          <label className="field">
            <span>Joriy parol</span>
            <PasswordInput value={current} onChange={setCurrent} autoComplete="current-password" autoFocus />
          </label>
          <label className="field">
            <span>Yangi parol</span>
            <PasswordInput value={next} onChange={setNext} autoComplete="new-password" />
            <small className={problem ? "field__error" : "muted"}>{problem ?? "Kamida 8 belgi, harf va raqam bilan"}</small>
          </label>
          <label className="field">
            <span>Yangi parolni takrorlang</span>
            <PasswordInput value={repeat} onChange={setRepeat} autoComplete="new-password" />
            {mismatch && <small className="field__error">Parollar bir xil emas</small>}
          </label>
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </form>
      )}
    </Sheet>
  );
}
