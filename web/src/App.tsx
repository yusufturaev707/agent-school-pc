import { Navigate, Route, Routes } from "react-router-dom";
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
import { UpdatesPage } from "./pages/UpdatesPage";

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
              <Route index element={<OverviewPage />} />
              <Route path="command" element={<CommandPage />} />
              <Route path="analytics" element={<AnalyticsPage />} />
              <Route path="explore" element={<ExplorePage />} />
              <Route path="map" element={<MapPage />} />
              <Route path="districts" element={<DistrictsPage />} />
              <Route path="schools" element={<SchoolsPage />} />
              <Route path="org" element={<OrgPage />} />
              <Route path="devices" element={<DevicesPage />} />
              <Route path="devices/:id" element={<DevicePage />} />
              <Route path="alerts" element={<AlertsPage />} />
              <Route path="logs" element={<LogsPage />} />
              {user.role === "republic" && <Route path="updates" element={<UpdatesPage />} />}
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </PageMetaProvider>
      </TooltipProvider>
    </LiveStatusProvider>
  );
}
