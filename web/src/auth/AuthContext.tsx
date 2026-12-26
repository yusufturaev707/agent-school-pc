import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, setUnauthorizedHandler, tokenStore } from "../api/client";
import type { Permission, User } from "../api/types";
import { can } from "./access";

interface AuthState {
  user: User | null;
  loading: boolean;
  login: (username: string, password: string) => Promise<void>;
  logout: () => void;
  /** Rol yoki ruxsatlar o'zgargach joriy foydalanuvchini qayta yuklash */
  reload: () => Promise<void>;
  /** Parol almashtirilgach server bergan yangi token (eski sessiyalar yopiladi) */
  replaceToken: (token: string) => void;
}

const AuthContext = createContext<AuthState | null>(null);

/**
 * Token localStorage'da saqlanadi (oddiy va tushunarli). Yuqori xavfsizlik
 * talab qilinsa — httpOnly cookie'ga o'tkazish mumkin; qolgan kod o'zgarmaydi.
 */
export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(Boolean(tokenStore.get()));

  const logout = useCallback(() => {
    tokenStore.clear();
    setUser(null);
  }, []);

  // Sahifa yangilanganda: token bor bo'lsa, foydalanuvchini qayta yuklaymiz
  useEffect(() => {
    setUnauthorizedHandler(logout);
    if (!tokenStore.get()) return;
    api<User>("/api/auth/me")
      .then(setUser)
      .catch(() => tokenStore.clear())
      .finally(() => setLoading(false));
  }, [logout]);

  const reload = useCallback(async () => {
    if (!tokenStore.get()) return;
    setUser(await api<User>("/api/auth/me"));
  }, []);

  const replaceToken = useCallback((token: string) => tokenStore.set(token), []);

  const login = useCallback(async (username: string, password: string) => {
    const res = await api<{ access_token: string; user: User }>("/api/auth/login", {
      method: "POST",
      body: { username, password },
    });
    tokenStore.set(res.access_token);
    setUser(res.user);
  }, []);

  return <AuthContext.Provider value={{ user, loading, login, logout, reload, replaceToken }}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth AuthProvider ichida ishlatilishi kerak");
  return ctx;
}

/** Joriy foydalanuvchi (faqat himoyalangan sahifalarda — u yerda user doim bor). */
export function useUser(): User {
  const { user } = useAuth();
  if (!user) throw new Error("foydalanuvchi yo'q");
  return user;
}

/** Ruxsat tekshiruvi: `const allowed = useCan(); allowed("devices.command")`. */
export function useCan(): (...perms: Permission[]) => boolean {
  const { user } = useAuth();
  return useCallback((...perms: Permission[]) => can(user, ...perms), [user]);
}
