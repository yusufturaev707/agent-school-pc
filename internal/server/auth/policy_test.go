package auth

import (
	"strings"
	"testing"
)

func perms(ps ...Permission) map[Permission]bool {
	m := map[Permission]bool{}
	for _, p := range ps {
		m[p] = true
	}
	return m
}

func ptr16(v int16) *int16 { return &v }
func ptr32(v int32) *int32 { return &v }

// Migratsiyadagi tizim rollari (00008) — bog'liqliklari to'liq va darajaga mos bo'lishi kerak.
var seedRoles = map[string]struct {
	level Level
	perms []string
}{
	"republic": {LevelRepublic, []string{"dashboard.view", "analytics.view", "map.view", "devices.view", "devices.software", "alerts.view", "events.view",
		"updates.view", "users.view", "devices.edit", "devices.command", "devices.uninstall", "alerts.resolve", "org.manage", "schools.location", "users.manage"}},
	"region": {LevelRegion, []string{"dashboard.view", "analytics.view", "map.view", "devices.view", "devices.software", "alerts.view", "events.view",
		"users.view", "devices.edit", "devices.command", "devices.uninstall", "alerts.resolve", "org.manage", "schools.location", "users.manage"}},
	"district": {LevelDistrict, []string{"dashboard.view", "analytics.view", "map.view", "devices.view", "devices.software", "alerts.view", "events.view",
		"users.view", "devices.edit", "alerts.resolve", "org.manage", "schools.location", "users.manage"}},
	"school": {LevelSchool, []string{"dashboard.view", "analytics.view", "map.view", "devices.view", "devices.software", "alerts.view", "events.view",
		"devices.edit", "alerts.resolve"}},
}

func TestSeedRolesValid(t *testing.T) {
	for code, r := range seedRoles {
		if _, err := NormalizePermissions(r.level, r.perms); err != nil {
			t.Errorf("%s: %v", code, err)
		}
	}
	// Ierarxiya: har quyi daraja yuqoridagisidan ko'p ruxsatga ega emas (aks holda yuqori daraja
	// quyi daraja foydalanuvchisini yarata olmasdi)
	chain := []string{"republic", "region", "district", "school"}
	for i := 1; i < len(chain); i++ {
		up := User{}.WithPermissions(EffectivePermissions(nil, seedRoles[chain[i-1]].perms))
		if !up.Covers(EffectivePermissions(nil, seedRoles[chain[i]].perms)) {
			t.Errorf("%s roli %s rolidagi barcha ruxsatlarga ega emas", chain[i-1], chain[i])
		}
	}
	admin := "admin"
	if len(EffectivePermissions(&admin, nil)) != len(Permissions) {
		t.Error("admin roli doim barcha ruxsatlarga ega bo'lishi kerak")
	}
}

func TestNormalizePermissions(t *testing.T) {
	got, err := NormalizePermissions(LevelSchool, []string{"devices.edit", "devices.view", "devices.view"})
	if err != nil || strings.Join(got, ",") != "devices.view,devices.edit" {
		t.Fatalf("tartib va takror: %v %v", got, err)
	}
	for _, c := range []struct {
		level Level
		perms []string
		want  string
	}{
		{LevelSchool, []string{"nope"}, "noma'lum"},
		{LevelRegion, []string{"users.view", "roles.manage"}, "faqat respublika"},
		{LevelRegion, []string{"updates.view"}, "faqat respublika"},
		{LevelSchool, []string{"devices.command"}, "kerak"},
		{LevelSchool, []string{"alerts.resolve"}, "kerak"},
	} {
		if _, err := NormalizePermissions(c.level, c.perms); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v %v: xato %v, kutilgan %q", c.level, c.perms, err, c.want)
		}
	}
}

func TestCanManageUser(t *testing.T) {
	regionPerms := EffectivePermissions(nil, seedRoles["region"].perms)
	districtPerms := EffectivePermissions(nil, seedRoles["district"].perms)
	schoolPerms := EffectivePermissions(nil, seedRoles["school"].perms)
	republicPerms := EffectivePermissions(nil, seedRoles["republic"].perms)
	adminCode := "admin"
	adminPerms := EffectivePermissions(&adminCode, nil)

	admin := User{ID: 1, Level: LevelRepublic}.WithPermissions(adminPerms)
	republic := User{ID: 2, Level: LevelRepublic}.WithPermissions(republicPerms)
	region3 := User{ID: 3, Level: LevelRegion, RegionID: ptr16(3)}.WithPermissions(regionPerms)
	district41 := User{ID: 4, Level: LevelDistrict, DistrictID: ptr32(41)}.WithPermissions(districtPerms)
	school7 := User{ID: 5, Level: LevelSchool, SchoolID: ptr32(7)}.WithPermissions(schoolPerms)

	schoolIn41 := Target{ID: 10, Level: LevelSchool, Path: Path{3, 41, 7}, Perms: schoolPerms}
	schoolIn42 := Target{ID: 11, Level: LevelSchool, Path: Path{3, 42, 8}, Perms: schoolPerms}
	schoolInRegion9 := Target{ID: 12, Level: LevelSchool, Path: Path{9, 90, 900}, Perms: schoolPerms}
	districtIn41 := Target{ID: 13, Level: LevelDistrict, Path: Path{3, 41, 0}, Perms: districtPerms}
	regionUser := Target{ID: 14, Level: LevelRegion, Path: Path{3, 0, 0}, Perms: regionPerms}
	adminTarget := Target{ID: 15, Level: LevelRepublic, Perms: adminPerms}
	republicTarget := Target{ID: 16, Level: LevelRepublic, Perms: republicPerms}
	// tuman darajasidagi, lekin buyruq yuborish ruxsati bor qo'shimcha rol
	strongDistrict := Target{ID: 17, Level: LevelDistrict, Path: Path{3, 41, 0}, Perms: perms(PermDevicesView, PermDevicesCommand)}

	cases := []struct {
		name  string
		actor User
		t     Target
		want  error
	}{
		{"admin — hammani", admin, adminTarget, nil},
		{"admin — respublika boshqaruvchisini", admin, republicTarget, nil},
		{"respublika — admin'ni emas (kuchliroq)", republic, adminTarget, ErrStrongerRole},
		{"respublika — o'z darajasidagini", republic, republicTarget, nil},
		{"respublika — maktabni", republic, schoolInRegion9, nil},
		{"o'zini emas", admin, Target{ID: 1, Level: LevelRepublic, Perms: adminPerms}, ErrSelf},
		{"viloyat — o'z viloyati maktabini", region3, schoolIn42, nil},
		{"viloyat — boshqa viloyatni emas", region3, schoolInRegion9, ErrOutOfScope},
		{"viloyat — respublika foydalanuvchisini emas", region3, republicTarget, ErrOutOfScope},
		{"viloyat — o'z viloyati darajasidagini", region3, regionUser, nil},
		{"tuman — o'z tumani maktabini", district41, schoolIn41, nil},
		{"tuman — qo'shni tuman maktabini emas", district41, schoolIn42, ErrOutOfScope},
		{"tuman — viloyat foydalanuvchisini emas", district41, regionUser, ErrOutOfScope},
		{"tuman — o'zida yo'q ruxsatli rolni emas", district41, strongDistrict, ErrStrongerRole},
		{"tuman — o'z tumanidagi tuman foydalanuvchisini", district41, districtIn41, nil},
		{"maktab — ruxsati yo'q", school7, schoolIn41, ErrNoPermission},
		{"yangi foydalanuvchi (ID 0)", district41, Target{Level: LevelSchool, Path: Path{3, 41, 7}, Perms: schoolPerms}, nil},
	}
	for _, c := range cases {
		if got := c.actor.CanManageUser(c.t); got != c.want {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, c.want)
		}
	}
}

func TestCanAssignRole(t *testing.T) {
	district := User{ID: 4, Level: LevelDistrict, DistrictID: ptr32(41)}.WithPermissions(EffectivePermissions(nil, seedRoles["district"].perms))
	if !district.CanAssignRole(LevelSchool, EffectivePermissions(nil, seedRoles["school"].perms)) {
		t.Error("tuman maktab rolini bera olishi kerak")
	}
	if district.CanAssignRole(LevelRegion, EffectivePermissions(nil, seedRoles["school"].perms)) {
		t.Error("tuman viloyat darajasidagi rolni bera olmasligi kerak")
	}
	if district.CanAssignRole(LevelSchool, perms(PermDevicesView, PermDevicesCommand)) {
		t.Error("tuman o'zida yo'q ruxsatli rolni bera olmasligi kerak")
	}
}

func TestCanChangeRole(t *testing.T) {
	adminCode := "admin"
	admin := User{ID: 1, Level: LevelRepublic, Role: RoleRef{ID: 1, Code: &adminCode}}.WithPermissions(EffectivePermissions(&adminCode, nil))
	republic := User{ID: 2, Level: LevelRepublic, Role: RoleRef{ID: 2}}.WithPermissions(EffectivePermissions(nil, seedRoles["republic"].perms))
	regionWithRoles := User{ID: 3, Level: LevelRegion, Role: RoleRef{ID: 3}}.WithPermissions(perms(PermRolesManage, PermUsersView))
	school := EffectivePermissions(nil, seedRoles["school"].perms)
	all := EffectivePermissions(&adminCode, nil)

	cases := []struct {
		name  string
		actor User
		c     RoleChange
		want  error
	}{
		{"admin maktab rolini o'zgartiradi", admin, RoleChange{RoleID: 5, Code: "school", OldPerms: school, NewPerms: school, PermsEdit: true}, nil},
		{"admin rolining ruxsatlari qat'iy", admin, RoleChange{RoleID: 1, Code: "admin", OldPerms: all, NewPerms: school, PermsEdit: true}, ErrRoleLocked},
		{"admin rolining nomi o'zgaradi", admin, RoleChange{RoleID: 1, Code: "admin", PermsEdit: false}, nil},
		{"roles.manage'siz — yo'q", republic, RoleChange{RoleID: 5, OldPerms: school, NewPerms: school, PermsEdit: true}, ErrNoPermission},
		{"respublikadan past daraja — yo'q", regionWithRoles, RoleChange{RoleID: 5, OldPerms: school, NewPerms: school, PermsEdit: true}, ErrRoleNotGlobal},
	}
	for _, c := range cases {
		if got := c.actor.CanChangeRole(c.c); got != c.want {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, c.want)
		}
	}
	// o'z roli va o'zida yo'q ruxsat
	limited := User{ID: 9, Level: LevelRepublic, Role: RoleRef{ID: 9}}.WithPermissions(perms(PermRolesManage, PermUsersView, PermDevicesView))
	if err := limited.CanChangeRole(RoleChange{RoleID: 9, OldPerms: perms(PermDevicesView), NewPerms: perms(PermDevicesView), PermsEdit: true}); err != ErrOwnRole {
		t.Errorf("o'z roli: %v", err)
	}
	if err := limited.CanChangeRole(RoleChange{RoleID: 5, OldPerms: perms(PermDevicesView), NewPerms: perms(PermDevicesView, PermDevicesCommand), PermsEdit: true}); err != ErrStrongerRole {
		t.Errorf("o'zida yo'q ruxsat: %v", err)
	}
	if err := limited.CanChangeRole(RoleChange{RoleID: 5, OldPerms: perms(PermDevicesView, PermDevicesCommand), NewPerms: perms(PermDevicesView), PermsEdit: true}); err != ErrStrongerRole {
		t.Errorf("o'zidan kuchli rolni kamaytirish ham mumkin emas: %v", err)
	}
}
