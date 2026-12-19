import { Navigate, Route, Routes } from "react-router-dom";
import { useAuth } from "./auth/AuthContext";
import { Layout } from "./components/Layout";
import { TooltipProvider } from "./components/Tooltip";
import { LiveStatusProvider } from "./hooks/LiveStatus";
import { DashboardPage } from "./pages/DashboardPage";
import { DevicePage } from "./pages/DevicePage";
import { DevicesPage } from "./pages/DevicesPage";
import { LoginPage } from "./pages/LoginPage";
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
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<DashboardPage />} />
            <Route path="devices" element={<DevicesPage />} />
            <Route path="devices/:id" element={<DevicePage />} />
            {user.role === "republic" && <Route path="updates" element={<UpdatesPage />} />}
            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </TooltipProvider>
    </LiveStatusProvider>
  );
}
