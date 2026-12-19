import { NavLink, Outlet } from "react-router-dom";
import { useAuth, useUser } from "../auth/AuthContext";
import { useLiveStatus } from "../hooks/LiveStatus";

const ROLE_LABEL = { republic: "Respublika", region: "Viloyat", district: "Tuman", school: "Maktab" } as const;

export function Layout() {
  const user = useUser();
  const { logout } = useAuth();
  const { connected } = useLiveStatus();

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">Maktab kompyuterlari</div>
        <nav>
          <NavLink to="/" end>
            Statistika
          </NavLink>
          <NavLink to="/devices">Kompyuterlar</NavLink>
          {user.role === "republic" && <NavLink to="/updates">Yangilanishlar</NavLink>}
        </nav>
        <div className="topbar-right">
          <span className="live" title={connected ? "Jonli yangilanish ishlayapti" : "Jonli aloqa uzilgan — qayta ulanmoqda"}>
            <span className={connected ? "live-dot on" : "live-dot"} />
            {connected ? "Jonli" : "Uzilgan"}
          </span>
          <span className="muted small">
            {user.full_name} · {ROLE_LABEL[user.role]}
          </span>
          <button className="btn-ghost" onClick={logout}>
            Chiqish
          </button>
        </div>
      </header>
      <main className="content">
        <Outlet />
      </main>
    </div>
  );
}
