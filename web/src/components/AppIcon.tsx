import { createContext, useContext, useEffect, useMemo, useState, useSyncExternalStore, type ReactNode } from "react";
import { api } from "../api/client";
import { appBrand, appVendor, type Brand } from "../lib/brands";
import { appMeta, CATEGORY_META } from "../lib/apps";
import { Ic } from "./Icon";

// ------------------------------------------------------------------ ikonkalar ombori
//
// Agent kompyuterdagi dasturlarning haqiqiy ikonkasini (PNG) serverga yuboradi; panel
// kalit ("exe:chrome.exe", "sw:7-zip 24.08") bo'yicha sha256 ni so'raydi va rasmni
// /api/app-icons/{sha} dan oladi (o'zgarmas, brauzer keshida qoladi).
// Har bir AppIcon o'z kalitini ro'yxatga yozadi; ombor ularni 60 ms ichida yig'ib,
// bitta so'rov bilan yuboradi.

type Listener = () => void;

class IconStore {
  private shas = new Map<string, string | null>();
  private pending = new Set<string>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private listeners = new Set<Listener>();
  private version = 0;
  private endpoint: string;

  constructor(endpoint: string) {
    this.endpoint = endpoint;
  }

  subscribe = (l: Listener) => {
    this.listeners.add(l);
    return () => {
      this.listeners.delete(l);
    };
  };

  snapshot = () => this.version;

  get(key: string): string | null | undefined {
    return this.shas.get(key);
  }

  want(key: string) {
    if (this.shas.has(key) || this.pending.has(key)) return;
    this.pending.add(key);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), 60);
  }

  private async flush() {
    const keys = [...this.pending].slice(0, 500);
    keys.forEach((k) => this.pending.delete(k));
    if (this.pending.size) this.timer = setTimeout(() => void this.flush(), 0);
    let icons: Record<string, string> = {};
    try {
      icons = (await api<{ icons: Record<string, string> }>(this.endpoint, { method: "POST", body: { keys } })).icons ?? {};
    } catch {
      // Ikonka bo'lmasa — brend belgisi yoki qisqartma ko'rinadi; xato ko'rsatmaymiz
    }
    for (const k of keys) this.shas.set(k, icons[k] ?? null);
    this.version++;
    this.listeners.forEach((l) => l());
  }
}

const globalStore = new IconStore("/api/app-icons/map");
const IconStoreContext = createContext<IconStore>(globalStore);

/** Kompyuter sahifasi: avval shu kompyuterning o'z ikonkalari, keyin boshqalarniki. */
export function DeviceIconsProvider({ deviceId, children }: { deviceId: string; children: ReactNode }) {
  const store = useMemo(() => new IconStore(`/api/devices/${deviceId}/app-icons`), [deviceId]);
  return <IconStoreContext.Provider value={store}>{children}</IconStoreContext.Provider>;
}

/** Ikonka kaliti: o'rnatilgan dasturda agent yuborgani, faol oyna jarayonida "exe:<nom>". */
export function iconKeyFor(name: string, iconKey?: string | null): string {
  if (iconKey) return iconKey;
  const n = name.trim().toLowerCase().replace(/\s+/g, " ");
  if (!n) return "";
  return /\.(exe|bin)$/.test(n) ? `exe:${n}` : `sw:${n}`;
}

function useIconSha(key: string): string | null | undefined {
  const store = useContext(IconStoreContext);
  useSyncExternalStore(store.subscribe, store.snapshot);
  useEffect(() => {
    if (key) store.want(key);
  }, [store, key]);
  return key ? store.get(key) : null;
}

// ------------------------------------------------------------------ belgilar

/** Juda och yoki juda to'q brend rangi fon ustida ko'rinmaydi — mavzu matn rangini olamiz. */
export function brandInk(hex: string): string {
  const n = parseInt(hex.slice(1), 16);
  const [r, g, bl] = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  const lum = 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  return lum < 0.03 || lum > 0.75 ? "var(--on-surface)" : hex;
}

/** Brend belgisi (Intel, NVIDIA, Apple ...) — tonal fon ustida brend rangida. */
export function BrandIcon({ brand, size = "m", title }: { brand: Brand; size?: "s" | "m"; title?: string }) {
  return (
    <span className={`brand-ico${size === "s" ? " brand-ico--s" : ""}`} title={title ?? brand.title} style={{ color: brandInk(brand.hex) }}>
      <svg viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">
        {brand.parts ? brand.parts.map((p) => <path key={p.path} d={p.path} fill={p.fill} />) : <path d={brand.path} />}
      </svg>
    </span>
  );
}

/**
 * Dasturni ishlab chiqargan kompaniya belgisi (Microsoft, Google, Telegram ...). Kompaniya noma'lum
 * bo'lsa — dasturning o'z ikonkasi: kompyuterdan kelgan rasm yoki qisqartma (AppIcon).
 */
export function AppVendorIcon({ name }: { name: string }) {
  const vendor = appVendor(name);
  return vendor ? <BrandIcon brand={vendor} size="s" /> : <AppIcon name={name} size="s" category={false} />;
}

/**
 * Dastur belgisi. Tartib: 1) kompyuterdan kelgan haqiqiy ikonka, 2) brend belgisi
 * (Simple Icons), 3) dasturga xos rangdagi qisqartma ("W", "Py") va toifa nishoni.
 */
export function AppIcon({
  name,
  publisher,
  iconKey,
  size = "m",
  category = true,
}: {
  name: string;
  publisher?: string | null;
  iconKey?: string | null;
  size?: "s" | "m";
  category?: boolean;
}) {
  const m = appMeta(name, publisher);
  const cat = CATEGORY_META[m.category];
  const sha = useIconSha(iconKeyFor(name, iconKey));
  const [broken, setBroken] = useState<string | null>(null);
  const brand = appBrand(name, publisher);
  const cls = size === "s" ? "app-ico app-ico--s" : "app-ico";
  const badge = category && size === "m" && (
    <span className="app-ico__cat" title={cat.label}>
      <Ic name={cat.icon} size="xs" />
    </span>
  );

  if (sha && broken !== sha) {
    return (
      <span className={`${cls} app-ico--img`} aria-hidden="true">
        <img src={`/api/app-icons/${sha}`} alt="" loading="lazy" decoding="async" draggable={false} onError={() => setBroken(sha)} />
        {badge}
      </span>
    );
  }
  if (brand) {
    return (
      <span className={`${cls} app-ico--brand`} style={{ color: brandInk(brand.hex) }} title={brand.title} aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="currentColor">
          <path d={brand.path} />
        </svg>
        {badge}
      </span>
    );
  }
  return (
    <span className={cls} style={{ background: m.color }} title={cat.label} aria-hidden="true">
      {m.abbr}
      {badge}
    </span>
  );
}
