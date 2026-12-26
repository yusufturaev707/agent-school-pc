import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useAnalytics } from "../api/analytics";
import { api, qs } from "../api/client";
import type { DeviceRow, Level, Page } from "../api/types";
import { NET_LABEL, netMatch } from "../lib/network";
import { canOpen, LEVEL_LABEL } from "../auth/access";
import { useAuth, useCan, useUser } from "../auth/AuthContext";
import { useLiveStatus } from "../hooks/LiveStatus";
import { fmtNumber, isoDay } from "../lib/format";
import { addDays } from "../lib/range";
import { useTheme } from "../lib/theme";
import { Ic, type IconName } from "./Icon";
import { useCurrentPageMeta } from "./PageMeta";
import { ChangePasswordSheet } from "./ChangePassword";
import { StatusBadge } from "./Status";

/** "Tuzilma" bo'limi nomi foydalanuvchi darajasiga qarab: respublika -> Hududlar, viloyat -> Tumanlar ... */
// "Tumanlar" va "Maktablar" endi alohida sahifalar — kesim sahifasi foydalanuvchi doirasi nomi bilan
const EXPLORE_LABEL: Record<Level, string> = { republic: "Hududlar", region: "Viloyat kesimi", district: "Tuman kesimi", school: "Maktab" };

const RAIL_KEY = "school-agent.rail";

interface NavItem {
  to: string;
  label: string;
  icon: IconName;
  hint?: string;
  count?: number;
  badge?: number;
  end?: boolean;
}

/** Ilova karkasi: chapda navigatsiya paneli (yig'iladi), tepada sarlavha, qidiruv va holat. */
export function Shell() {
  const user = useUser();
  const allowed = useCan();
  const { logout } = useAuth();
  const [theme, toggleTheme] = useTheme();
  const [pwOpen, setPwOpen] = useState(false);
  // Tanlov saqlanmagan bo'lsa: tor ekranda (noutbuk) menyu yig'ilgan holatda boshlanadi
  const [rail, setRail] = useState(() => {
    const saved = localStorage.getItem(RAIL_KEY);
    return saved === null ? window.innerWidth < 1500 : saved === "1";
  });
  const [open, setOpen] = useState(false); // mobil: modal panel
  const location = useLocation();
  const meta = useCurrentPageMeta();
  const { version } = useLiveStatus();

  // Navigatsiyadagi raqamlar: kompyuterlar soni va oxirgi 30 kundagi hal qilinmagan ogohlantirishlar
  // (yig'ma statistika — monitoring yoki tahlil ruxsati bilan; raqam faqat sahifa ochiq bo'lsa ko'rinadi)
  const [nonce, setNonce] = useState(0);
  useThrottledLive(version, () => setNonce((n) => n + 1));
  const counts = useAnalytics(
    allowed("dashboard.view", "analytics.view")
      ? { metrics: ["devices", "online", "open_alerts"], from: isoDay(addDays(new Date(), -29)), to: isoDay(new Date()) }
      : null,
    {},
    nonce,
  );
  const [total, online, openAlerts] = counts.data?.rows[0]?.values ?? [];
  const alertsBadge = allowed("alerts.view") ? openAlerts : undefined;

  useEffect(() => setOpen(false), [location.pathname]); // sahifa almashganda mobil panel yopiladi
  const toggleRail = () =>
    setRail((r) => {
      localStorage.setItem(RAIL_KEY, r ? "0" : "1");
      return !r;
    });

  const allSections: { title: string; items: NavItem[] }[] = [
    {
      title: "Asosiy",
      items: [
        { to: "/", label: "Umumiy panel", icon: "home", end: true },
        { to: "/command", label: "Boshqaruv markazi", hint: "Xulosalar, reyting, xavfsizlik", icon: "layers" },
        { to: "/analytics", label: "Tahlil", hint: "Istalgan kesimda statistika", icon: "chart" },
      ],
    },
    {
      title: "Tuzilma",
      items: [
        { to: "/map", label: "Xarita", hint: "2D / 3D, maktablar", icon: "map" },
        { to: "/explore", label: EXPLORE_LABEL[user.level], icon: user.level === "republic" ? "grid" : "school" },
        { to: "/districts", label: "Tumanlar", hint: "Xaritada, reyting", icon: "pin" },
        { to: "/schools", label: "Maktablar", hint: "Xaritada, holati", icon: "school" },
        { to: "/devices", label: "Kompyuterlar", icon: "monitor", count: total ?? undefined },
        { to: "/org", label: "Tuzilmani boshqarish", hint: "Viloyat, tuman, maktab qo'shish", icon: "edit" },
      ],
    },
    {
      title: "Nazorat",
      items: [
        { to: "/alerts", label: "Xavflar", hint: "Ogohlantirishlar, hal qilish", icon: "alert", badge: alertsBadge ?? undefined },
        { to: "/logs", label: "Loglar", hint: "Barcha hodisalar, jonli", icon: "terminal" },
        { to: "/updates", label: "Yangilanishlar", icon: "upload" },
      ],
    },
    {
      title: "Kirish huquqlari",
      items: [
        { to: "/users", label: "Foydalanuvchilar", hint: "Qo'shish, rol berish, bloklash", icon: "users" },
        { to: "/roles", label: "Rollar va ruxsatlar", hint: "Kim nima qila oladi", icon: "key" },
      ],
    },
  ];
  // Menyuda faqat ochiladigan sahifalar (qaysi rol nimani ko'rishi — auth/access.ts)
  const sections = allSections.map((sec) => ({ ...sec, items: sec.items.filter((it) => canOpen(user, it.to)) })).filter((sec) => sec.items.length > 0);

  const initials = (user.full_name || user.username)
    .split(/\s+/)
    .map((w) => w[0])
    .slice(0, 2)
    .join("")
    .toUpperCase();

  return (
    <div className={["shell", rail && "shell--rail", open && "shell--open"].filter(Boolean).join(" ")}>
      <aside className="drawer" aria-label="Asosiy navigatsiya">
        <div className="drawer__head">
          <Link to="/" className="drawer__brand" title="Maktab kompyuterlari">
            <span className="drawer__logo">
              <Ic name="shield" />
            </span>
            <span className="drawer__brandtext">
              <b>Maktab nazorati</b>
              <small>Kompyuterlar monitoringi</small>
            </span>
          </Link>
          <button
            className="icon-btn drawer__toggle"
            onClick={toggleRail}
            title={rail ? "Panelni yoyish" : "Panelni yig'ish"}
            aria-label="Panelni yig'ish yoki yoyish"
          >
            <Ic name="menuFold" />
          </button>
        </div>
        {canOpen(user, "/analytics") && (
          <Link to="/analytics" className="drawer__fab" title="Hisobot tuzish">
            <Ic name="sparkles" />
            <span>Hisobot tuzish</span>
          </Link>
        )}
        <nav className="drawer__nav">
          {sections.map((s) => (
            <div key={s.title} className="drawer__nav">
              <div className="drawer__section">{s.title}</div>
              {s.items.map((it) => (
                <NavLink key={it.to} to={it.to} end={it.end} className="drawer__item" title={it.label}>
                  <span className="drawer__icon">
                    <Ic name={it.icon} />
                    {!!it.badge && <span className="drawer__dot" />}
                  </span>
                  <span className="drawer__label">
                    {it.label}
                    {it.hint && <small>{it.hint}</small>}
                  </span>
                  {it.count !== undefined && <span className="drawer__count">{fmtNumber(it.count)}</span>}
                  {!!it.badge && <span className="drawer__badge">{it.badge > 99 ? "99+" : it.badge}</span>}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>
        <div className="drawer__foot">
          <button className="drawer__item" onClick={toggleTheme} title="Mavzu">
            <span className="drawer__icon">
              <Ic name={theme === "dark" ? "sun" : "moon"} />
            </span>
            <span className="drawer__label">{theme === "dark" ? "Yorug' mavzu" : "Qorong'i mavzu"}</span>
          </button>
          <button className="drawer__item" onClick={logout} title="Chiqish">
            <span className="drawer__icon">
              <Ic name="logout" />
            </span>
            <span className="drawer__label">Chiqish</span>
          </button>
          <button className="drawer__profile" onClick={() => setPwOpen(true)} title="Profil: parolni almashtirish">
            <span className="avatar" aria-hidden="true">
              {initials}
            </span>
            <span className="drawer__profile-text">
              <span className="drawer__profile-name">{user.full_name || user.username}</span>
              <span className="muted small">
                {user.role.name} · {LEVEL_LABEL[user.level]}
              </span>
            </span>
            <Ic name="key" size="s" />
          </button>
        </div>
      </aside>
      {open && <div className="scrim" onClick={() => setOpen(false)} />}

      <div className="shell__main">
        <header className="appbar">
          <button className="icon-btn appbar__menu" onClick={() => setOpen(true)} aria-label="Menyuni ochish">
            <Ic name="menu" />
          </button>
          <div className="appbar__title">
            {meta.crumbs && meta.crumbs.length > 0 && (
              <nav className="appbar__crumbs" aria-label="Joylashuv">
                {meta.crumbs.map((c, i) => (
                  <span key={i} style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                    {i > 0 && <span aria-hidden="true">›</span>}
                    {c.to ? <Link to={c.to}>{c.label}</Link> : <span>{c.label}</span>}
                  </span>
                ))}
              </nav>
            )}
            <h1>{meta.title}</h1>
          </div>
          <GlobalSearch />
          <div className="appbar__actions">
            <LivePill online={online ?? undefined} />
            {canOpen(user, "/alerts") && (
              <Link to="/alerts" className="icon-btn" title="Ogohlantirishlar" aria-label="Ogohlantirishlar">
                <Ic name="bell" />
                {!!alertsBadge && <span className="icon-btn__dot" />}
              </Link>
            )}
            <button className="icon-btn" onClick={toggleTheme} title={theme === "dark" ? "Yorug' mavzu" : "Qorong'i mavzu"} aria-label="Mavzuni almashtirish">
              <Ic name={theme === "dark" ? "sun" : "moon"} />
            </button>
          </div>
        </header>
        <main className="content">
          <div className="container">
            <Outlet />
          </div>
        </main>
      </div>
      {pwOpen && <ChangePasswordSheet onClose={() => setPwOpen(false)} />}
    </div>
  );
}

/** Jonli aloqa holati + Toshkent vaqti (har soniyada faqat shu kichik komponent qayta chiziladi). */
function LivePill({ online }: { online?: number }) {
  const { connected } = useLiveStatus();
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const t = window.setInterval(() => setNow(new Date()), 1000);
    return () => window.clearInterval(t);
  }, []);
  const time = now.toLocaleTimeString("uz-UZ", { timeZone: "Asia/Tashkent", hour12: false });
  return (
    <span
      className={connected ? "live-pill" : "live-pill is-off"}
      title={
        connected ? `Jonli yangilanish ishlayapti${online !== undefined ? ` · ${fmtNumber(online)} ta onlayn` : ""}` : "Jonli aloqa uzilgan — qayta ulanmoqda"
      }
    >
      <span className="pulse" />
      {time}
    </span>
  );
}

/** Jonli xabarlar kelganda chaqiradi, lekin ko'pi bilan har 20 soniyada bir marta. */
function useThrottledLive(version: number, fn: () => void) {
  const last = useRef(0);
  const fnRef = useRef(fn);
  fnRef.current = fn;
  useEffect(() => {
    if (version === 0) return;
    const wait = Math.max(0, last.current + 20_000 - Date.now());
    const t = window.setTimeout(() => {
      last.current = Date.now();
      fnRef.current();
    }, wait);
    return () => window.clearTimeout(t);
  }, [version]);
}

// ------------------------------------------------------------------ global qidiruv

interface SearchHit {
  key: string;
  title: string;
  sub: string;
  kind: string;
  to: string;
  device?: DeviceRow;
}

const PAGES: { title: string; to: string; words: string }[] = [
  { title: "Umumiy panel", to: "/", words: "umumiy panel bosh dashboard" },
  { title: "Boshqaruv markazi", to: "/command", words: "boshqaruv markazi rahbar xulosa reyting xavfsizlik indeks oqim" },
  { title: "Tahlil — hisobot konstruktori", to: "/analytics", words: "tahlil hisobot statistika konstruktor analytics" },
  { title: "Xarita (2D / 3D)", to: "/map", words: "xarita map 3d hudud viloyat tuman maktab joylashuv" },
  { title: "Hududlar va maktablar", to: "/explore", words: "hudud viloyat tuman maktab jadval" },
  { title: "Tumanlar (xaritada)", to: "/districts", words: "tuman tumanlar shahar xarita reyting onlayn" },
  { title: "Maktablar (xaritada)", to: "/schools", words: "maktab maktablar xarita joylashuv koordinata holat" },
  { title: "Kompyuterlar ro'yxati", to: "/devices", words: "kompyuter ro'yxat qurilma" },
  { title: "Tuzilmani boshqarish", to: "/org", words: "tuzilma boshqarish qo'shish tahrirlash o'chirish viloyat tuman maktab crud" },
  { title: "Xavflar (ogohlantirishlar)", to: "/alerts", words: "xavf ogohlantirish alert tamper hardware himoya hal qilish" },
  { title: "Loglar — hodisalar jurnali", to: "/logs", words: "log loglar hodisa jurnal event jonli xato agent" },
  { title: "Agent yangilanishlari", to: "/updates", words: "yangilanish versiya reliz rollout" },
  { title: "Foydalanuvchilar", to: "/users", words: "foydalanuvchi foydalanuvchilar user login parol blok rol" },
  { title: "Rollar va ruxsatlar", to: "/roles", words: "rol rollar ruxsat ruxsatlar huquq permission admin" },
];

function GlobalSearch() {
  const navigate = useNavigate();
  const user = useUser();
  const input = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState("");
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(0);
  const [devices, setDevices] = useState<DeviceRow[]>([]);
  const [loading, setLoading] = useState(false);

  // Ctrl+K (yoki /) — qidiruvga o'tish
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const typing = e.target instanceof HTMLElement && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName);
      if ((e.key === "k" && (e.ctrlKey || e.metaKey)) || (e.key === "/" && !typing)) {
        e.preventDefault();
        input.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Yozib bo'lgach 250ms dan keyin kompyuterlarni qidiradi (ro'yxatni ko'rish ruxsati bo'lsa)
  const canDevices = canOpen(user, "/devices");
  useEffect(() => {
    const term = q.trim();
    if (term.length < 2 || !canDevices) {
      setDevices([]);
      return;
    }
    let cancelled = false;
    setLoading(true);
    const t = window.setTimeout(() => {
      api<Page<DeviceRow>>(`/api/devices${qs({ q: term, page_size: 8 })}`)
        .then((r) => !cancelled && setDevices(r.items))
        .catch(() => !cancelled && setDevices([]))
        .finally(() => !cancelled && setLoading(false));
    }, 250);
    return () => {
      cancelled = true;
      window.clearTimeout(t);
    };
  }, [q, canDevices]);

  const hits: SearchHit[] = useMemo(() => {
    const term = q.trim().toLowerCase();
    if (!term) return [];
    const pages = PAGES.filter((p) => canOpen(user, p.to) && (p.title.toLowerCase().includes(term) || p.words.includes(term))).map((p) => ({
      key: p.to,
      title: p.title,
      sub: "Bo'lim",
      kind: "Sahifa",
      to: p.to,
    }));
    const devs = devices.map((d) => {
      // IP yoki MAC bo'yicha topilgan bo'lsa — nima mos kelgani ham ko'rinsin
      const m = netMatch(d, q);
      const sub = m ? `${d.school_name} · ${NET_LABEL[m]} ${d[m]}` : d.school_name;
      return { key: d.id, title: d.hostname, sub, kind: "Kompyuter", to: `/devices/${d.id}`, device: d };
    });
    return [...devs, ...pages];
  }, [q, devices, user]);

  useEffect(() => setActive(0), [hits.length]);

  const go = useCallback(
    (hit: SearchHit) => {
      navigate(hit.to);
      setQ("");
      input.current?.blur();
    },
    [navigate],
  );

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((a) => Math.min(hits.length - 1, a + 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((a) => Math.max(0, a - 1));
    } else if (e.key === "Enter" && hits[active]) {
      go(hits[active]);
    } else if (e.key === "Escape") {
      setQ("");
      input.current?.blur();
    }
  };

  const showMenu = focused && q.trim().length > 0;
  return (
    <div className="gsearch">
      <label className="search">
        <Ic name="search" size="s" />
        <input
          ref={input}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => window.setTimeout(() => setFocused(false), 150)}
          onKeyDown={onKeyDown}
          placeholder={canDevices ? "Kompyuter, IP, MAC yoki bo'lim…" : "Bo'lim…"}
          aria-label="Qidiruv"
          role="combobox"
          aria-expanded={showMenu}
        />
        <kbd>Ctrl K</kbd>
      </label>
      {showMenu && (
        <div className="gsearch__menu" role="listbox">
          {hits.map((h, i) => (
            <div
              key={h.key}
              role="option"
              aria-selected={i === active}
              className={i === active ? "gsearch__item is-active" : "gsearch__item"}
              onMouseDown={(e) => {
                e.preventDefault();
                go(h);
              }}
              onMouseEnter={() => setActive(i)}
            >
              <Ic name={h.device ? "monitor" : "chevron"} size="s" />
              <span>
                {h.title}
                <small>{h.sub}</small>
              </span>
              {h.device ? <StatusBadge status={h.device.status} /> : <em>{h.kind}</em>}
            </div>
          ))}
          {hits.length === 0 && <div className="gsearch__empty">{loading ? "Qidirilmoqda…" : "Hech narsa topilmadi"}</div>}
        </div>
      )}
    </div>
  );
}
