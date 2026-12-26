import { useAuth, useUser } from "../auth/AuthContext";
import { Ic } from "../components/Icon";
import { usePageMeta } from "../components/PageMeta";

/** Foydalanuvchi rolida birorta sahifa ruxsati yo'q (masalan, hamma ruxsat olib qo'yilgan qo'shimcha rol). */
export function NoAccessPage() {
  const user = useUser();
  const { logout } = useAuth();
  usePageMeta({ title: "Ruxsat yo'q" });
  return (
    <div className="empty-state" style={{ marginTop: "4rem" }}>
      <span className="empty-state__icon">
        <Ic name="lock" />
      </span>
      <h3>Sahifalarni ko'rish uchun ruxsat berilmagan</h3>
      <p className="muted">«{user.role.name}» rolida hozircha birorta bo'lim ochilmagan. Ruxsat berish uchun administratoringizga murojaat qiling.</p>
      <button className="btn" onClick={logout}>
        <Ic name="logout" size="s" /> Chiqish
      </button>
    </div>
  );
}
