package auth

import "errors"

// Foydalanuvchi va rollarni boshqarish qoidalari (imtiyoz oshirishdan himoya).
//
//  1. Foydalanuvchi faqat O'Z DOIRASIDAGI foydalanuvchilarni boshqaradi: viloyat mas'uli —
//     o'z viloyati, uning tumanlari va maktablari foydalanuvchilarini; respublika darajasidagini — yo'q.
//  2. Foydalanuvchiga beriladigan rolning barcha ruxsatlari boshqaruvchining o'zida ham bo'lishi
//     kerak: hech kim o'zidan "kuchliroq" foydalanuvchi yarata olmaydi va unday foydalanuvchini
//     tahrirlay, bloklay, o'chira olmaydi (masalan, respublika boshqaruvchisi — administratorni).
//  3. O'z hisobini bu yo'l bilan o'zgartirib bo'lmaydi (o'z rolini oshirish yoki o'zini bloklab
//     qo'yishning oldini olish). O'z paroli — alohida, joriy parol bilan.
//  4. Rollar global (hamma doiralar uchun bitta) — ularni faqat respublika darajasida
//     "roles.manage" ruxsati bilan o'zgartirish mumkin; administrator roli ruxsatlari o'zgarmaydi,
//     o'z roli ham o'zgartirilmaydi.

// Target — boshqarilayotgan (yoki yaratilayotgan) foydalanuvchi.
type Target struct {
	ID    int32 // yaratilayotgan bo'lsa 0
	Level Level
	Path  Path
	Perms map[Permission]bool
}

var (
	ErrNoPermission  = errors.New("Bu amal uchun ruxsatingiz yo'q")
	ErrSelf          = errors.New("O'z hisobingizni bu yerda o'zgartira olmaysiz (parolni profil menyusidan almashtiring)")
	ErrOutOfScope    = errors.New("Foydalanuvchi sizning doirangizdan tashqarida")
	ErrStrongerRole  = errors.New("Bu rolda sizda yo'q ruxsatlar bor — uni bera olmaysiz")
	ErrRoleLocked    = errors.New("Tizim administratori roli doim barcha ruxsatlarga ega — ruxsatlari va darajasi o'zgarmaydi")
	ErrOwnRole       = errors.New("O'z rolingizning ruxsatlarini o'zgartira olmaysiz")
	ErrRoleNotGlobal = errors.New("Rollarni faqat respublika darajasidagi foydalanuvchi boshqaradi")
)

// CanManageUser — `u` foydalanuvchi `t` ni boshqara oladimi (yaratish, tahrirlash, bloklash, parol, o'chirish).
// Tahrirlashda eski va yangi holat uchun alohida chaqiriladi.
func (u User) CanManageUser(t Target) error {
	switch {
	case !u.Can(PermUsersManage):
		return ErrNoPermission
	case t.ID != 0 && t.ID == u.ID:
		return ErrSelf
	case !t.Level.Valid() || !u.CanSee(t.Path, t.Level):
		return ErrOutOfScope
	case !u.Covers(t.Perms):
		return ErrStrongerRole
	}
	return nil
}

// CanAssignRole — `u` foydalanuvchilarga shu rolni bera oladimi (rol darajasi doiradan yuqori emas
// va ruxsatlari `u` da ham bor). Panelda rol tanlash ro'yxatini filtrlash uchun.
func (u User) CanAssignRole(level Level, perms map[Permission]bool) bool {
	return u.Can(PermUsersManage) && level.Valid() && level.Within(u.Level) && u.Covers(perms)
}

// RoleChange — rolni yaratish/tahrirlash/o'chirish so'rovi.
type RoleChange struct {
	RoleID    int32  // yaratishda 0
	Code      string // tizim roli kodi (bo'sh — qo'shimcha rol)
	OldPerms  map[Permission]bool
	NewPerms  map[Permission]bool
	PermsEdit bool // ruxsatlar yoki daraja o'zgaryaptimi
}

// CanChangeRole — `u` rolni o'zgartira oladimi.
func (u User) CanChangeRole(c RoleChange) error {
	switch {
	case !u.Can(PermRolesManage):
		return ErrNoPermission
	case u.Level != LevelRepublic:
		return ErrRoleNotGlobal
	case !c.PermsEdit:
		return nil // faqat nomi/tavsifi
	case c.Code == RoleAdmin:
		return ErrRoleLocked
	case c.RoleID != 0 && c.RoleID == u.Role.ID:
		return ErrOwnRole
	case !u.Covers(c.OldPerms) || !u.Covers(c.NewPerms):
		return ErrStrongerRole
	}
	return nil
}
