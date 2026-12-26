import type { ReactElement } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import type { User } from "./api/types";
import { canOpen, homePath } from "./auth/access";
import { useAuth } from "./auth/AuthContext";
import { PageMetaProvider } from "./components/PageMeta";
import { Shell } from "./components/Shell";
import { TooltipProvider } from "./components/Tooltip";
import { LiveStatusProvider } from "./hooks/LiveStatus";
import { AlertsPage } from "./pages/AlertsPage";
import { LogsPage } from "./pages/LogsPage";
import { AnalyticsPage } from "./pages/analytics/AnalyticsPage";
import { DevicePage } from "./pages/DevicePage";
import { DevicesPage } from "./pages/DevicesPage";
import { DistrictsPage } from "./pages/DistrictsPage";
import { ExplorePage } from "./pages/ExplorePage";
import { MapPage } from "./pages/MapPage";
import { OrgPage } from "./pages/OrgPage";
import { LoginPage } from "./pages/LoginPage";
import { CommandPage } from "./pages/CommandPage";
import { OverviewPage } from "./pages/OverviewPage";
import { SchoolsPage } from "./pages/SchoolsPage";
import { NoAccessPage } from "./pages/NoAccessPage";
import { RolesPage } from "./pages/RolesPage";
import { UpdatesPage } from "./pages/UpdatesPage";
import { UsersPage } from "./pages/UsersPage";

export function App() {
  const { user, loading } = useAuth();
  if (loading) return <p className="muted center">Yuklanmoqda…</p>;

  // Kirmagan foydalanuvchi faqat login sahifasini ko'radi
  if (!user) {
    return (
      <Routes>
        <Route path="*" element={<LoginPage />} />
      </Routes>
    );
  }

  return (
    <LiveStatusProvider>
      <TooltipProvider>
        <PageMetaProvider>
          <Routes>
            <Route element={<Shell />}>
              <Route index element={guard(user, "/", <OverviewPage />)} />
              <Route path="command" element={guard(user, "/command", <CommandPage />)} />
              <Route path="analytics" element={guard(user, "/analytics", <AnalyticsPage />)} />
              <Route path="explore" element={guard(user, "/explore", <ExplorePage />)} />
              <Route path="map" element={guard(user, "/map", <MapPage />)} />
              <Route path="districts" element={guard(user, "/districts", <DistrictsPage />)} />
              <Route path="schools" element={guard(user, "/schools", <SchoolsPage />)} />
              <Route path="org" element={guard(user, "/org", <OrgPage />)} />
              <Route path="devices" element={guard(user, "/devices", <DevicesPage />)} />
              <Route path="devices/:id" element={guard(user, "/devices", <DevicePage />)} />
              <Route path="alerts" element={guard(user, "/alerts", <AlertsPage />)} />
              <Route path="logs" element={guard(user, "/logs", <LogsPage />)} />
              <Route path="updates" element={guard(user, "/updates", <UpdatesPage />)} />
              <Route path="users" element={guard(user, "/users", <UsersPage />)} />
              <Route path="roles" element={guard(user, "/roles", <RolesPage />)} />
              <Route path="no-access" element={<NoAccessPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </PageMetaProvider>
      </TooltipProvider>
    </LiveStatusProvider>
  );
}

/**
 * Sahifa ruxsat bilan: ruxsati yo'q foydalanuvchi o'zi ocha oladigan birinchi sahifaga
 * (bosh sahifa ham yopiq bo'lsa) yoki "ruxsat yo'q" sahifasiga yo'naltiriladi.
 */
function guard(user: User, path: string, page: ReactElement): ReactElement {
  if (canOpen(user, path)) return page;
  const home = homePath(user);
  return <Navigate to={home && home !== path ? home : "/no-access"} replace />;
}
