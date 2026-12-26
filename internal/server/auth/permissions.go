package auth

import (
	"fmt"
	"slices"
)

// Permission — foydalanuvchi o'z doirasida (Scope) nima qila olishi.
// Doira (QAYERNI ko'radi) roldagi darajadan, ruxsat (NIMA qiladi) roldagi ruxsatlar ro'yxatidan olinadi.
//
// Bazada faqat kodlar saqlanadi (roles.permissions). Kodni o'zgartirish — migratsiya talab qiladi.
type Permission string

const (
	// Ko'rish
	PermDashboardView  Permission = "dashboard.view"   // umumiy panel, boshqaruv markazi, tumanlar, maktablar
	PermAnalyticsView  Permission = "analytics.view"   // tahlil konstruktori
	PermMapView        Permission = "map.view"         // xarita
	PermDevicesView    Permission = "devices.view"     // kompyuterlar ro'yxati va tafsilotlari
	PermDevicesSoft    Permission = "devices.software" // o'rnatilgan dasturlar va ulardan foydalanish
	PermAlertsView     Permission = "alerts.view"      // xavflar (ogohlantirishlar)
	PermEventsView     Permission = "events.view"      // loglar (hodisalar jurnali)
	PermUpdatesView    Permission = "updates.view"     // agent versiyalari va relizlar
	PermUsersView      Permission = "users.view"       // foydalanuvchilar ro'yxati
	PermDevicesEdit    Permission = "devices.edit"     // kompyuter holatini belgilash (ishchi / buzuq)
	PermDevicesCommand Permission = "devices.command"  // kompyuterga buyruq yuborish
	PermDevicesRemove  Permission = "devices.uninstall"
	PermAlertsResolve  Permission = "alerts.resolve"
	PermOrgManage      Permission = "org.manage"       // viloyat / tuman / maktab qo'shish, tahrirlash, o'chirish
	PermSchoolLocation Permission = "schools.location" // maktab joylashuvini xaritada belgilash
	PermUsersManage    Permission = "users.manage"
	PermRolesManage    Permission = "roles.manage"
	PermUpdatesManage  Permission = "updates.manage"
)

// PermissionInfo — admin panelda ko'rsatiladigan tavsif.
type PermissionInfo struct {
	Code        Permission `json:"code"`
	Group       string     `json:"group"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	// RepublicOnly — faqat respublika darajasidagi rolga beriladi (global ma'lumot yoki global amal).
	RepublicOnly bool `json:"republic_only"`
	// Requires — bu ruxsat ma'noga ega bo'lishi uchun kerak bo'lgan boshqa ruxsatlar
	// (masalan, buyruq yuborish uchun kompyuterni ko'rish kerak). Saqlashda tekshiriladi.
	Requires []Permission `json:"requires"`
}

// Guruhlar (panelda shu tartibda)
const (
	GroupMonitoring = "Monitoring"
	GroupDevices    = "Kompyuterlar"
	GroupSecurity   = "Xavfsizlik va jurnal"
	GroupOrg        = "Tuzilma va xarita"
	GroupAccess     = "Foydalanuvchilar va rollar"
	GroupUpdates    = "Agent yangilanishlari"
)

// Permissions — barcha ruxsatlar (panelda ko'rsatish tartibida).
var Permissions = []PermissionInfo{
	{Code: PermDashboardView, Group: GroupMonitoring, Label: "Monitoring panellari",
		Description: "Umumiy panel, boshqaruv markazi, tumanlar va maktablar reytingi — yig'ma ko'rsatkichlar " +
			"(sonlar, foizlar), alohida kompyuterlar ro'yxatisiz"},
	{Code: PermAnalyticsView, Group: GroupMonitoring, Label: "Tahlil va hisobotlar",
		Description: "Hisobot konstruktori: yig'ma ko'rsatkichlarni istalgan kesimda tuzish va CSV yuklab olish"},
	// Xarita hududlarni yig'ma monitoring ko'rsatkichlari bilan bo'yaydi — monitoring ruxsatisiz ishlamaydi
	{Code: PermMapView, Group: GroupOrg, Label: "Xarita",
		Description: "Viloyat, tuman, maktab va kompyuterlarni xaritada ko'rish (ko'rsatkichlar monitoring panellaridan olinadi)",
		Requires:    []Permission{PermDashboardView}},
	{Code: PermSchoolLocation, Group: GroupOrg, Label: "Maktab joylashuvini belgilash",
		Description: "Maktab koordinatasini xaritada o'rnatish yoki o'zgartirish", Requires: []Permission{PermMapView}},
	{Code: PermOrgManage, Group: GroupOrg, Label: "Tuzilmani boshqarish",
		Description: "O'z doirasida viloyat, tuman va maktab qo'shish, tahrirlash, o'chirish"},

	{Code: PermDevicesView, Group: GroupDevices, Label: "Kompyuterlarni ko'rish",
		Description: "Ro'yxat, uskunalar, tashqi qurilmalar, yoqilish tarixi"},
	{Code: PermDevicesSoft, Group: GroupDevices, Label: "Dasturlar va foydalanish",
		Description: "O'rnatilgan dasturlar, o'zgarishlar va dasturlardan foydalanish vaqti", Requires: []Permission{PermDevicesView}},
	{Code: PermDevicesEdit, Group: GroupDevices, Label: "Holatini belgilash",
		Description: "Kompyuterni ishchi yoki buzuq deb belgilash", Requires: []Permission{PermDevicesView}},
	{Code: PermDevicesCommand, Group: GroupDevices, Label: "Buyruq yuborish",
		Description: "Agentni yangilash, sozlamani o'zgartirish, inventarni qayta yuborish", Requires: []Permission{PermDevicesView}},
	{Code: PermDevicesRemove, Group: GroupDevices, Label: "Agentni o'chirish kodi",
		Description: "Kompyuterdan agentni olib tashlash uchun bir martalik ruxsat kodi berish", Requires: []Permission{PermDevicesView}},

	{Code: PermAlertsView, Group: GroupSecurity, Label: "Xavflarni ko'rish",
		Description: "Ogohlantirishlar ro'yxati va tafsilotlari: uskuna almashtirilishi, agentga aralashish va boshqalar " +
			"(ularning umumiy soni monitoring panellarida ham ko'rinadi)"},
	{Code: PermAlertsResolve, Group: GroupSecurity, Label: "Xavfni hal qilish",
		Description: "Ogohlantirishni ko'rib chiqilgan (hal qilingan) deb belgilash", Requires: []Permission{PermAlertsView}},
	{Code: PermEventsView, Group: GroupSecurity, Label: "Loglar",
		Description: "Barcha hodisalar jurnali: yoqilish, o'chirish, aloqa, o'zgarishlar"},

	{Code: PermUsersView, Group: GroupAccess, Label: "Foydalanuvchilarni ko'rish",
		Description: "O'z doirasidagi foydalanuvchilar ro'yxati va ularning rollari"},
	{Code: PermUsersManage, Group: GroupAccess, Label: "Foydalanuvchilarni boshqarish",
		Description: "O'z doirasida foydalanuvchi qo'shish, tahrirlash, bloklash va parolini tiklash. " +
			"Faqat o'zidagi ruxsatlardan oshmaydigan rollarni bera oladi", Requires: []Permission{PermUsersView}},
	{Code: PermRolesManage, Group: GroupAccess, Label: "Rollar va ruxsatlarni boshqarish",
		Description: "Rol yaratish, rolga ruxsat berish yoki olish", RepublicOnly: true, Requires: []Permission{PermUsersView}},

	{Code: PermUpdatesView, Group: GroupUpdates, Label: "Yangilanishlarni ko'rish",
		Description: "Agent versiyalari, relizlar va tarqatish holati", RepublicOnly: true},
	{Code: PermUpdatesManage, Group: GroupUpdates, Label: "Relizlarni boshqarish",
		Description: "Yangi agent versiyasini ro'yxatga olish, tarqatish foizi va pauza", RepublicOnly: true,
		Requires: []Permission{PermUpdatesView}},
}

var permIndex = func() map[Permission]PermissionInfo {
	m := make(map[Permission]PermissionInfo, len(Permissions))
	for _, p := range Permissions {
		m[p.Code] = p
	}
	return m
}()

// AllPermissions — barcha ruxsat kodlari.
func AllPermissions() []Permission {
	out := make([]Permission, len(Permissions))
	for i, p := range Permissions {
		out[i] = p.Code
	}
	return out
}

// Known — ma'lum ruxsatmi.
func (p Permission) Known() bool { _, ok := permIndex[p]; return ok }

// RoleAdmin — "Tizim administratori" tizim rolining kodi: doim barcha ruxsatlarga ega.
const RoleAdmin = "admin"

// EffectivePermissions — rolning amaldagi ruxsatlari: noma'lum kodlar tashlanadi
// (eski bazadagi qoldiq), admin roli esa doim hammasiga ega (keyin qo'shilganlari ham).
func EffectivePermissions(roleCode *string, stored []string) map[Permission]bool {
	set := make(map[Permission]bool, len(stored))
	if roleCode != nil && *roleCode == RoleAdmin {
		for _, p := range Permissions {
			set[p.Code] = true
		}
		return set
	}
	for _, s := range stored {
		if p := Permission(s); p.Known() {
			set[p] = true
		}
	}
	return set
}

// NormalizePermissions — rol uchun ruxsatlar ro'yxatini tekshiradi va katalog tartibida qaytaradi.
// Noma'lum kod, takror, faqat-respublika ruxsati quyi darajali rolda va yetishmayotgan bog'liq
// ruxsat (masalan buyruq yuborish bor-u, kompyuterni ko'rish yo'q) — xato.
func NormalizePermissions(level Level, raw []string) ([]string, error) {
	set := make(map[Permission]bool, len(raw))
	for _, s := range raw {
		p := Permission(s)
		info, ok := permIndex[p]
		if !ok {
			return nil, fmt.Errorf("noma'lum ruxsat: %q", s)
		}
		if info.RepublicOnly && level != LevelRepublic {
			return nil, fmt.Errorf("«%s» ruxsati faqat respublika darajasidagi rolga beriladi", info.Label)
		}
		set[p] = true
	}
	out := make([]string, 0, len(set))
	for _, info := range Permissions {
		if !set[info.Code] {
			continue
		}
		for _, req := range info.Requires {
			if !set[req] {
				return nil, fmt.Errorf("«%s» uchun «%s» ruxsati ham kerak", info.Label, permIndex[req].Label)
			}
		}
		out = append(out, string(info.Code))
	}
	return out, nil
}

// Can — foydalanuvchida ruxsat bormi.
func (u User) Can(p Permission) bool { return u.perms[p] }

// CanAny — ruxsatlardan kamida bittasi bormi.
func (u User) CanAny(ps ...Permission) bool {
	return slices.ContainsFunc(ps, u.Can)
}

// Covers — `perms` dagi barcha ruxsatlar foydalanuvchida ham bormi. Imtiyoz oshirishdan himoya:
// foydalanuvchi o'zida yo'q ruxsatni (rol orqali) boshqaga bera olmaydi.
func (u User) Covers(perms map[Permission]bool) bool {
	for p, on := range perms {
		if on && !u.perms[p] {
			return false
		}
	}
	return true
}
