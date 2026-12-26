package e2e

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"testing"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// TestRBAC — rollar, ruxsatlar va foydalanuvchilar: har bir rol faqat o'z doirasini ko'radi,
// ruxsatsiz amal rad etiladi, hech kim o'zidan kuchliroq foydalanuvchi yarata olmaydi,
// ruxsat/blok/parol o'zgarishi darhol kuchga kiradi.
func TestRBAC(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := func(sql string, args ...any) int32 {
		t.Helper()
		var v int32
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}

	// --- tuzilma: R (D1: S1, D2: S2) va boshqa viloyat R9 (D9: S9)
	region := id(`SELECT id FROM regions WHERE code = $1`, "r"+e.suffix)
	d1 := id(`SELECT id FROM districts WHERE region_id = $1 AND code = 'd1'`, region)
	s1 := e.schoolID()
	d2 := id(`INSERT INTO districts (region_id, code, name) VALUES ($1, 'd2', 'Qo''shni tuman') RETURNING id`, region)
	s2 := id(`INSERT INTO schools (district_id, code, name) VALUES ($1, 's2', 'Qo''shni maktab') RETURNING id`, d2)
	region9 := id(`INSERT INTO regions (code, name) VALUES ($1, 'Boshqa viloyat') RETURNING id`, "x"+e.suffix)
	d9 := id(`INSERT INTO districts (region_id, code, name) VALUES ($1, 'd9', 'Boshqa tuman') RETURNING id`, region9)
	s9 := id(`INSERT INTO schools (district_id, code, name) VALUES ($1, 's9', 'Boshqa maktab') RETURNING id`, d9)

	enrollAt := func(school int32, host string) string {
		var out enrolled
		e.call("POST", "/api/agent/enroll", "enroll", map[string]any{
			"school_id": school, "hostname": host, "os": "windows", "os_version": "Windows 11", "agent_version": "1.0.0",
			"hardware": []protocol.HardwareComponent{{Kind: protocol.HWCPU, Model: "Intel i5", Serial: host}},
		}, 200, &out)
		return out.DeviceID
	}
	pc1, pc2, pc9 := enrollAt(s1, "pc-s1"), enrollAt(s2, "pc-s2"), enrollAt(s9, "pc-s9")

	// --- rollar
	var roles []struct {
		ID          int32             `json:"id"`
		Code        *string           `json:"code"`
		Name        string            `json:"name"`
		Level       string            `json:"level"`
		Permissions []auth.Permission `json:"permissions"`
		UsersCount  int32             `json:"users_count"`
		CanAssign   bool              `json:"can_assign"`
		CanEdit     bool              `json:"can_edit"`
		PermsLocked bool              `json:"perms_locked"`
	}
	e.call("GET", "/api/roles", "", nil, 200, &roles)
	roleID := map[string]int32{}
	for _, r := range roles {
		if r.Code != nil {
			roleID[*r.Code] = r.ID
			if *r.Code == "admin" && (len(r.Permissions) != len(auth.Permissions) || !r.PermsLocked || r.CanEdit) {
				t.Fatalf("admin roli: %+v", r)
			}
		}
	}
	for _, c := range []string{"admin", "republic", "region", "district", "school"} {
		if roleID[c] == 0 {
			t.Fatalf("tizim roli yo'q: %s (%+v)", c, roles)
		}
	}

	// --- foydalanuvchilar (admin yaratadi)
	const pw = "Parol-2026"
	create := func(token, username string, role int32, scope map[string]any, want int) int32 {
		t.Helper()
		body := map[string]any{"username": username + e.suffix, "password": pw, "full_name": "Test " + username, "role_id": role}
		for k, v := range scope {
			body[k] = v
		}
		var out struct {
			ID int32 `json:"id"`
		}
		e.call("POST", "/api/users", token, body, want, &out)
		return out.ID
	}
	login := func(username, password string, want int) string {
		t.Helper()
		var out struct {
			AccessToken string `json:"access_token"`
		}
		e.call("POST", "/api/auth/login", "", map[string]string{"username": username + e.suffix, "password": password}, want, &out)
		return out.AccessToken
	}
	respID := create("", "resp", roleID["republic"], nil, 201)
	vilID := create("", "vil", roleID["region"], map[string]any{"region_id": region}, 201)
	tumID := create("", "tum", roleID["district"], map[string]any{"district_id": d1}, 201)
	makID := create("", "mak", roleID["school"], map[string]any{"school_id": s1}, 201)
	_ = vilID
	resp, vil, tum, mak := login("resp", pw, 200), login("vil", pw, 200), login("tum", pw, 200), login("mak", pw, 200)

	// Rollar ro'yxatidagi foydalanuvchilar soni butun tizim bo'yicha — faqat respublika darajasiga beriladi
	var rolesVil []struct {
		Code       *string `json:"code"`
		UsersCount *int32  `json:"users_count"`
	}
	e.call("GET", "/api/roles", vil, nil, 200, &rolesVil)
	for _, r := range rolesVil {
		if r.UsersCount != nil {
			t.Fatalf("viloyat foydalanuvchisiga butun tizimdagi son ko'rinmasligi kerak: %+v", r)
		}
	}

	// Foydalanuvchilar ro'yxatida doiraning to'liq yo'li (maktab foydalanuvchisi uchun viloyat va tuman ham)
	var ulist []struct {
		ID         int32  `json:"id"`
		RegionID   *int32 `json:"region_id"`
		DistrictID *int32 `json:"district_id"`
		SchoolID   *int32 `json:"school_id"`
	}
	e.call("GET", "/api/users", vil, nil, 200, &ulist)
	foundMak := false
	for _, u := range ulist {
		if u.ID == makID {
			foundMak = true
			if u.RegionID == nil || *u.RegionID != int32(region) || u.DistrictID == nil || *u.DistrictID != d1 || u.SchoolID == nil || *u.SchoolID != s1 {
				t.Fatalf("maktab foydalanuvchisi yo'li: %+v", u)
			}
		}
		if u.ID == respID {
			t.Fatal("viloyat foydalanuvchisi respublika foydalanuvchisini ko'rmasligi kerak")
		}
	}
	if !foundMak {
		t.Fatal("viloyat foydalanuvchisi o'z viloyatidagi maktab foydalanuvchisini ko'rishi kerak")
	}

	// /me: daraja, rol va ruxsatlar
	var me auth.User
	e.call("GET", "/api/auth/me", tum, nil, 200, &me)
	if me.Level != auth.LevelDistrict || me.Role.Code == nil || *me.Role.Code != "district" || *me.DistrictID != d1 ||
		!slices.Contains(me.Permissions, auth.PermDevicesView) || slices.Contains(me.Permissions, auth.PermDevicesCommand) {
		t.Fatalf("tuman /me: %+v", me)
	}

	// --- 1) Ko'rish doirasi: kompyuterlar ro'yxati
	devices := func(token string) []string {
		t.Helper()
		var out struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		e.call("GET", "/api/devices?page_size=200", token, nil, 200, &out)
		ids := []string{}
		for _, it := range out.Items {
			if it.ID == pc1 || it.ID == pc2 || it.ID == pc9 {
				ids = append(ids, it.ID)
			}
		}
		sort.Strings(ids)
		return ids
	}
	sorted := func(v ...string) []string { sort.Strings(v); return v }
	for _, c := range []struct {
		who, token string
		want       []string
	}{
		{"respublika", resp, sorted(pc1, pc2, pc9)},
		{"viloyat", vil, sorted(pc1, pc2)},
		{"tuman", tum, sorted(pc1)},
		{"maktab", mak, sorted(pc1)},
	} {
		if got := devices(c.token); !slices.Equal(got, c.want) {
			t.Errorf("%s kompyuterlari: %v, kutilgan %v", c.who, got, c.want)
		}
	}
	// Doiradan tashqaridagi kompyuter tafsiloti — 403
	e.call("GET", "/api/devices/"+pc9, vil, nil, 403, nil)
	e.call("GET", "/api/devices/"+pc2, tum, nil, 403, nil)
	e.call("GET", "/api/devices/"+pc2, mak, nil, 403, nil)
	e.call("GET", "/api/devices/"+pc1, mak, nil, 200, nil)

	// Xarita: maktablar faqat o'z doirasida; yuqori yoki qo'shni tugun so'ralsa — 403
	geoSchools := func(token string) []int32 {
		var out struct {
			Items []struct {
				ID int32 `json:"id"`
			} `json:"items"`
		}
		e.call("GET", "/api/geo/schools", token, nil, 200, &out)
		ids := []int32{}
		for _, it := range out.Items {
			if it.ID == s1 || it.ID == s2 || it.ID == s9 {
				ids = append(ids, it.ID)
			}
		}
		slices.Sort(ids)
		return ids
	}
	if got := geoSchools(vil); !slices.Equal(got, []int32{min(s1, s2), max(s1, s2)}) {
		t.Errorf("viloyat xaritasi: %v", got)
	}
	if got := geoSchools(tum); !slices.Equal(got, []int32{s1}) {
		t.Errorf("tuman xaritasi: %v", got)
	}
	if got := geoSchools(mak); !slices.Equal(got, []int32{s1}) {
		t.Errorf("maktab xaritasi: %v", got)
	}
	e.call("GET", fmt.Sprintf("/api/geo/schools?level=region&id=%d", region9), vil, nil, 403, nil)
	e.call("GET", fmt.Sprintf("/api/stats/summary?level=district&id=%d", d2), tum, nil, 403, nil)
	e.call("GET", "/api/stats/summary?level=republic", vil, nil, 403, nil)
	e.call("GET", fmt.Sprintf("/api/stats/summary?level=school&id=%d&from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z", s1), tum, nil, 200, nil)

	// --- 2) Ruxsatlar: amallar
	cmd := map[string]any{"command": "resend_inventory"}
	e.call("POST", "/api/devices/"+pc1+"/commands", mak, cmd, 403, nil)
	e.call("POST", "/api/devices/"+pc1+"/commands", tum, cmd, 403, nil) // tuman rolida buyruq yo'q
	e.call("POST", "/api/devices/"+pc1+"/commands", vil, cmd, 200, nil)
	e.call("POST", "/api/devices/"+pc1+"/uninstall-code", tum, nil, 403, nil)
	e.call("POST", "/api/devices/"+pc1+"/uninstall-code", vil, nil, 200, nil)
	e.call("PATCH", "/api/devices/"+pc1, mak, map[string]string{"condition": "broken"}, 200, nil)
	e.call("GET", "/api/users", mak, nil, 403, nil)
	e.call("GET", "/api/org/children", mak, nil, 403, nil)
	e.call("GET", "/api/updates/releases", vil, nil, 403, nil)
	e.call("GET", "/api/updates/releases", resp, nil, 200, nil)
	e.call("POST", "/api/updates/releases", resp, map[string]any{"version": "9.9.9"}, 403, nil) // updates.manage yo'q
	e.call("GET", "/api/stats/agent-versions", vil, nil, 403, nil)
	e.call("POST", "/api/roles", resp, map[string]any{"name": "X", "level": "school"}, 403, nil) // roles.manage yo'q

	// --- 3) Foydalanuvchilarni boshqarish: doira va imtiyoz oshirish
	create(tum, "mak2", roleID["school"], map[string]any{"school_id": s1}, 201)     // o'z tumani maktabi
	create(tum, "mak3", roleID["school"], map[string]any{"school_id": s2}, 403)     // qo'shni tuman
	create(tum, "tum2", roleID["region"], map[string]any{"region_id": region}, 403) // yuqori daraja
	create(tum, "resp2", roleID["republic"], nil, 403)
	create(vil, "mak9", roleID["school"], map[string]any{"school_id": s9}, 403) // boshqa viloyat
	create(vil, "tum3", roleID["district"], map[string]any{"district_id": d2}, 201)
	create(resp, "adm2", roleID["admin"], nil, 403)                           // respublika admin yarata olmaydi
	create("", "MAK", roleID["school"], map[string]any{"school_id": s1}, 409) // login band (harf farqsiz)
	create("", "bad", roleID["school"], nil, 422)                             // maktab tanlanmagan
	e.call("POST", "/api/users", "", map[string]any{"username": "weak" + e.suffix, "password": "12345678",
		"full_name": "Zaif Parol", "role_id": roleID["school"], "school_id": s1}, 422, nil)

	adminID := id(`SELECT id FROM users WHERE username = $1`, "admin"+e.suffix)
	upd := map[string]any{"full_name": "Yangi Nom", "role_id": roleID["republic"], "is_active": true}
	e.call("PUT", fmt.Sprintf("/api/users/%d", adminID), resp, upd, 403, nil) // kuchliroqni tahrirlay olmaydi
	e.call("PUT", fmt.Sprintf("/api/users/%d", adminID), "", upd, 403, nil)   // o'zini o'zgartira olmaydi
	e.call("PUT", fmt.Sprintf("/api/users/%d", respID), resp, upd, 403, nil)  // o'zini
	e.call("PUT", fmt.Sprintf("/api/users/%d", makID), tum,
		map[string]any{"full_name": "Maktab Mas'uli", "role_id": roleID["school"], "school_id": s2}, 403, nil) // qo'shni tumanga ko'chira olmaydi

	// Viloyat ro'yxati: o'z viloyatidagilar, respublika va admin — yo'q
	var list []struct {
		Username  string `json:"username"`
		CanManage bool   `json:"can_manage"`
	}
	e.call("GET", "/api/users", vil, nil, 200, &list)
	names := map[string]bool{}
	for _, u := range list {
		names[u.Username] = u.CanManage
	}
	for _, want := range []string{"vil", "tum", "mak", "mak2", "tum3"} {
		if _, ok := names[want+e.suffix]; !ok {
			t.Errorf("viloyat ro'yxatida %s yo'q", want)
		}
	}
	for _, not := range []string{"resp", "admin"} {
		if _, ok := names[not+e.suffix]; ok {
			t.Errorf("viloyat ro'yxatida %s bor (doiradan tashqari)", not)
		}
	}
	if names["vil"+e.suffix] || !names["tum"+e.suffix] {
		t.Errorf("can_manage: o'zi=%v, tuman=%v", names["vil"+e.suffix], names["tum"+e.suffix])
	}

	// --- 4) Rollar: yaratish, tekshiruv, darhol kuchga kirish
	e.call("POST", "/api/roles", "", map[string]any{"name": "Buzuq rol", "level": "school", "permissions": []string{"devices.command"}}, 422, nil)
	e.call("POST", "/api/roles", "", map[string]any{"name": "Buzuq rol", "level": "district", "permissions": []string{"updates.view"}}, 422, nil)
	var custom struct {
		ID int32 `json:"id"`
	}
	e.call("POST", "/api/roles", "", map[string]any{"name": "Kuzatuvchi " + e.suffix, "description": "Faqat ko'rish",
		"level": "school", "permissions": []string{"dashboard.view", "devices.view"}}, 201, &custom)
	e.call("POST", "/api/roles", "", map[string]any{"name": "kuzatuvchi " + e.suffix, "level": "school"}, 409, nil) // nom band
	kuzID := create("", "kuz", custom.ID, map[string]any{"school_id": s1}, 201)
	kuz := login("kuz", pw, 200)
	e.call("GET", "/api/devices/"+pc1, kuz, nil, 200, nil)
	e.call("GET", "/api/devices/"+pc1+"/software", kuz, nil, 403, nil)
	e.call("GET", "/api/alerts", kuz, nil, 403, nil)
	e.call("DELETE", fmt.Sprintf("/api/roles/%d", custom.ID), "", nil, 409, nil) // foydalanuvchisi bor

	// Xarita monitoring ko'rsatkichlariga tayanadi: monitoringsiz xarita ruxsati rad etiladi
	e.call("POST", "/api/roles", "", map[string]any{"name": "Faqat xarita" + e.suffix, "level": "school", "permissions": []string{"map.view"}}, 422, nil)

	// Maktab rolidan "dasturlar"ni olamiz — mavjud sessiyada darhol 403
	schoolPerms := []string{"dashboard.view", "analytics.view", "map.view", "devices.view", "alerts.view", "events.view", "devices.edit", "alerts.resolve"}
	e.call("GET", "/api/devices/"+pc1+"/software", mak, nil, 200, nil)
	e.call("PUT", fmt.Sprintf("/api/roles/%d", roleID["school"]), "", map[string]any{"name": "Maktab mas'uli", "level": "school", "permissions": schoolPerms}, 200, nil)
	e.call("GET", "/api/devices/"+pc1+"/software", mak, nil, 403, nil)
	e.call("PUT", fmt.Sprintf("/api/roles/%d", roleID["school"]), "", map[string]any{"name": "Maktab mas'uli", "level": "school",
		"permissions": append(schoolPerms, "devices.software")}, 200, nil)
	e.call("GET", "/api/devices/"+pc1+"/software", mak, nil, 200, nil)

	// Administrator roli qat'iy; tizim roli darajasi o'zgarmaydi va o'chirilmaydi
	e.call("PUT", fmt.Sprintf("/api/roles/%d", roleID["admin"]), "", map[string]any{"name": "Tizim administratori", "level": "republic", "permissions": []string{"dashboard.view"}}, 403, nil)
	e.call("PUT", fmt.Sprintf("/api/roles/%d", roleID["admin"]), "", map[string]any{"name": "Tizim administratori", "description": "Yangi tavsif", "level": "republic"}, 200, nil)
	e.call("PUT", fmt.Sprintf("/api/roles/%d", roleID["school"]), "", map[string]any{"name": "Maktab mas'uli", "level": "district", "permissions": schoolPerms}, 409, nil)
	e.call("DELETE", fmt.Sprintf("/api/roles/%d", roleID["school"]), "", nil, 409, nil)

	// --- 5) Sessiyalar: parol tiklash, bloklash, o'z parolini almashtirish
	e.call("PUT", fmt.Sprintf("/api/users/%d/password", kuzID), tum, map[string]string{"password": "Yangi-parol-1"}, 200, nil)
	e.call("GET", "/api/auth/me", kuz, nil, http.StatusUnauthorized, nil) // eski token yopildi
	login("kuz", pw, 401)
	kuz = login("kuz", "Yangi-parol-1", 200)

	e.call("PUT", fmt.Sprintf("/api/users/%d", kuzID), tum, map[string]any{"full_name": "Kuzatuvchi", "role_id": custom.ID, "school_id": s1, "is_active": false}, 200, nil)
	e.call("GET", "/api/auth/me", kuz, nil, 401, nil)
	login("kuz", "Yangi-parol-1", 401)

	e.call("PUT", "/api/auth/password", mak, map[string]string{"current_password": "noto'g'ri", "new_password": "Boshqa-parol-7"}, 422, nil)
	var fresh struct {
		AccessToken string `json:"access_token"`
	}
	e.call("PUT", "/api/auth/password", mak, map[string]string{"current_password": pw, "new_password": "Boshqa-parol-7"}, 200, &fresh)
	e.call("GET", "/api/auth/me", fresh.AccessToken, nil, 200, nil)
	e.call("GET", "/api/auth/me", mak, nil, 401, nil)

	// O'chirish: foydalanuvchisiz qo'shimcha rol o'chadi
	e.call("DELETE", fmt.Sprintf("/api/users/%d", kuzID), "", nil, 200, nil)
	e.call("DELETE", fmt.Sprintf("/api/roles/%d", custom.ID), "", nil, 200, nil)
	e.call("DELETE", fmt.Sprintf("/api/users/%d", tumID), mak, nil, 401, nil) // yopilgan sessiya
}
