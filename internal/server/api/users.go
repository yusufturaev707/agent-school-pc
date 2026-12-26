package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Foydalanuvchilar, rollar va ruxsatlar. Kim kimni boshqara olishi — auth/policy.go.

// ---------------------------------------------------------------- foydalanuvchilar ro'yxati

type userRoleRef struct {
	ID   int32   `json:"id"`
	Code *string `json:"code"`
	Name string  `json:"name"`
}

type userItem struct {
	ID           int32       `json:"id"`
	Username     string      `json:"username"`
	FullName     string      `json:"full_name"`
	Level        auth.Level  `json:"level"`
	Role         userRoleRef `json:"role"`
	RegionID     *int32      `json:"region_id"`
	DistrictID   *int32      `json:"district_id"`
	SchoolID     *int32      `json:"school_id"`
	RegionName   string      `json:"region_name"`
	DistrictName string      `json:"district_name"`
	SchoolName   string      `json:"school_name"`
	IsActive     bool        `json:"is_active"`
	CreatedAt    time.Time   `json:"created_at"`
	LastLoginAt  *time.Time  `json:"last_login_at"`
	IsSelf       bool        `json:"is_self"`
	CanManage    bool        `json:"can_manage"` // joriy foydalanuvchi uni tahrirlay oladimi
}

// GET /api/users — joriy foydalanuvchi doirasidagi foydalanuvchilar.
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	region, district, school := u.Scope().Filter()
	rows, err := s.q().ListUsers(r.Context(), db.ListUsersParams{RegionID: region, DistrictID: district, SchoolID: school})
	if err != nil {
		return err
	}
	items := make([]userItem, 0, len(rows))
	for _, row := range rows {
		t := auth.Target{
			ID: row.ID, Level: auth.Level(row.Level),
			Path:  userPath(auth.Level(row.Level), row.PathRegionID, row.PathDistrictID, row.SchoolID),
			Perms: auth.EffectivePermissions(row.RoleCode, row.RolePermissions),
		}
		items = append(items, userItem{
			ID: row.ID, Username: row.Username, FullName: row.FullName, Level: auth.Level(row.Level),
			Role: userRoleRef{ID: row.RoleID, Code: row.RoleCode, Name: row.RoleName},
			// Doiraning to'liq yo'li (maktab foydalanuvchisi uchun ham viloyat va tuman) — tahrirlash formasi uchun
			RegionID: nonZero(int32(row.PathRegionID)), DistrictID: nonZero(row.PathDistrictID), SchoolID: row.SchoolID,
			RegionName: row.RegionName, DistrictName: row.DistrictName, SchoolName: row.SchoolName,
			IsActive: row.IsActive, CreatedAt: row.CreatedAt, LastLoginAt: row.LastLoginAt,
			IsSelf: row.ID == u.ID, CanManage: u.CanManageUser(t) == nil,
		})
	}
	return writeJSON(w, http.StatusOK, items)
}

func nonZero(v int32) *int32 {
	if v == 0 {
		return nil
	}
	return &v
}

// userPath — foydalanuvchi doirasining to'liq yo'li (darajadan pastdagi maydonlar 0).
func userPath(level auth.Level, region int16, district int32, school *int32) auth.Path {
	p := auth.Path{}
	switch level {
	case auth.LevelRegion:
		p.RegionID = int32(region)
	case auth.LevelDistrict:
		p.RegionID, p.DistrictID = int32(region), district
	case auth.LevelSchool:
		p.RegionID, p.DistrictID = int32(region), district
		if school != nil {
			p.SchoolID = *school
		}
	}
	return p
}

// existingTarget — bazadagi foydalanuvchi (boshqaruv qoidalarini tekshirish uchun).
func (s *Server) existingTarget(ctx context.Context, id int32) (auth.Target, db.GetUserAdminRow, error) {
	row, err := s.q().GetUserAdmin(ctx, id)
	if store.IsNoRows(err) {
		return auth.Target{}, row, errNotFound("Foydalanuvchi topilmadi")
	}
	if err != nil {
		return auth.Target{}, row, err
	}
	level := auth.Level(row.Level)
	return auth.Target{
		ID: row.ID, Level: level, Path: userPath(level, row.PathRegionID, row.PathDistrictID, row.SchoolID),
		Perms: auth.EffectivePermissions(row.RoleCode, row.RolePermissions),
	}, row, nil
}

// ---------------------------------------------------------------- yaratish va tahrirlash

type userBody struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	FullName   string `json:"full_name"`
	RoleID     int32  `json:"role_id"`
	RegionID   *int32 `json:"region_id"`
	DistrictID *int32 `json:"district_id"`
	SchoolID   *int32 `json:"school_id"`
	IsActive   *bool  `json:"is_active"`
}

// assignment — rol va doira: tekshirilgan, bazaga yoziladigan ko'rinishda.
type assignment struct {
	level    auth.Level
	roleID   int32
	region   *int16
	district *int32
	school   *int32
	target   auth.Target
}

// resolveAssignment — rol va doira tuguni mavjudligini tekshiradi va target'ni quradi.
// Roldagi darajaga mos bitta ID olinadi, qolganlari e'tiborsiz (bazada NULL).
func (s *Server) resolveAssignment(ctx context.Context, b userBody, id int32) (assignment, error) {
	var a assignment
	if b.RoleID <= 0 {
		return a, errInvalid("Rolni tanlang")
	}
	role, err := s.q().GetRole(ctx, b.RoleID)
	if store.IsNoRows(err) {
		return a, errInvalid("Bunday rol yo'q")
	}
	if err != nil {
		return a, err
	}
	a.level, a.roleID = auth.Level(role.Level), role.ID
	sc := auth.Scope{Level: a.level}
	need := func(v *int32, what string) (int32, error) {
		if v == nil || *v <= 0 {
			return 0, errInvalid(what + "ni tanlang: «" + role.Name + "» roli shu darajada ishlaydi")
		}
		return *v, nil
	}
	switch a.level {
	case auth.LevelRegion:
		if sc.ID, err = need(b.RegionID, "Viloyat"); err != nil {
			return a, err
		}
		v := int16(sc.ID)
		a.region = &v
	case auth.LevelDistrict:
		if sc.ID, err = need(b.DistrictID, "Tuman"); err != nil {
			return a, err
		}
		a.district = &sc.ID
	case auth.LevelSchool:
		if sc.ID, err = need(b.SchoolID, "Maktab"); err != nil {
			return a, err
		}
		a.school = &sc.ID
	}
	path, ok, err := nodePath(ctx, s.q(), sc)
	if err != nil {
		return a, err
	}
	if !ok {
		return a, errInvalid("Tanlangan viloyat, tuman yoki maktab topilmadi")
	}
	a.target = auth.Target{ID: id, Level: a.level, Path: path, Perms: auth.EffectivePermissions(role.Code, role.Permissions)}
	return a, nil
}

var reUsername = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$`)

func validateUsername(name string) error {
	if !reUsername.MatchString(name) {
		return errInvalid("Login 3–32 belgi: lotin harflari, raqamlar, nuqta, chiziqcha va pastki chiziq; harf yoki raqam bilan boshlanadi")
	}
	return nil
}

func validateFullName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n < 3 || n > 120 {
		return "", errInvalid("F.I.Sh. 3–120 belgi bo'lishi kerak")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errInvalid("F.I.Sh.da ruxsat etilmagan belgi bor")
		}
	}
	return name, nil
}

// validatePassword — kamida 8 belgi, harf va raqam; bcrypt 72 baytdan uzunini qabul qilmaydi.
func validatePassword(p, username string) error {
	if utf8.RuneCountInString(p) < 8 {
		return errInvalid("Parol kamida 8 belgidan iborat bo'lishi kerak")
	}
	if len(p) > 72 {
		return errInvalid("Parol juda uzun (ko'pi bilan 72 bayt)")
	}
	var letter, digit bool
	for _, r := range p {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter || !digit {
		return errInvalid("Parolda kamida bitta harf va bitta raqam bo'lishi kerak")
	}
	if strings.EqualFold(p, username) {
		return errInvalid("Parol login bilan bir xil bo'lmasin")
	}
	return nil
}

// setPassword — parolni tekshirib o'rnatadi; foydalanuvchining barcha tokenlari yaroqsiz bo'ladi.
// Yangi token versiyasini qaytaradi.
func (s *Server) setPassword(ctx context.Context, id int32, username, password string) (int32, error) {
	if err := validatePassword(password, username); err != nil {
		return 0, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	return s.q().SetUserPassword(ctx, db.SetUserPasswordParams{ID: id, PasswordHash: hash})
}

func policyErr(err error) error {
	if errors.Is(err, auth.ErrNoPermission) || errors.Is(err, auth.ErrSelf) || errors.Is(err, auth.ErrOutOfScope) ||
		errors.Is(err, auth.ErrStrongerRole) || errors.Is(err, auth.ErrRoleLocked) || errors.Is(err, auth.ErrOwnRole) ||
		errors.Is(err, auth.ErrRoleNotGlobal) {
		return errForbidden(err.Error())
	}
	return err
}

// POST /api/users
func (s *Server) createUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var b userBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	ctx := r.Context()
	b.Username = strings.TrimSpace(b.Username)
	if err := validateUsername(b.Username); err != nil {
		return err
	}
	fullName, err := validateFullName(b.FullName)
	if err != nil {
		return err
	}
	if err := validatePassword(b.Password, b.Username); err != nil {
		return err
	}
	a, err := s.resolveAssignment(ctx, b, 0)
	if err != nil {
		return err
	}
	if err := u.CanManageUser(a.target); err != nil {
		return policyErr(err)
	}
	taken, err := s.q().UserUsernameTaken(ctx, b.Username)
	if err != nil {
		return err
	}
	if taken {
		return errConflict("Bu login band — boshqasini tanlang")
	}
	hash, err := auth.HashPassword(b.Password)
	if err != nil {
		return err
	}
	active := b.IsActive == nil || *b.IsActive
	id, err := s.q().CreateUser(ctx, db.CreateUserParams{
		Username: b.Username, PasswordHash: hash, FullName: fullName, Role: db.UserRole(a.level), RoleID: a.roleID,
		RegionID: a.region, DistrictID: a.district, SchoolID: a.school, IsActive: active,
	})
	if err != nil {
		return userDBErr(err)
	}
	s.Log.Info("foydalanuvchi yaratildi", "by", u.Username, "id", id, "username", b.Username, "role_id", a.roleID, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusCreated, map[string]int32{"id": id})
}

// PUT /api/users/{id} — F.I.Sh., rol, doira va faollik (login o'zgarmaydi).
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b userBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	ctx := r.Context()
	old, row, err := s.existingTarget(ctx, id)
	if err != nil {
		return err
	}
	if err := u.CanManageUser(old); err != nil {
		return policyErr(err)
	}
	fullName, err := validateFullName(b.FullName)
	if err != nil {
		return err
	}
	a, err := s.resolveAssignment(ctx, b, id)
	if err != nil {
		return err
	}
	if err := u.CanManageUser(a.target); err != nil {
		return policyErr(err)
	}
	active := row.IsActive
	if b.IsActive != nil {
		active = *b.IsActive
	}
	if err := s.q().UpdateUser(ctx, db.UpdateUserParams{
		ID: id, FullName: fullName, Role: db.UserRole(a.level), RoleID: a.roleID,
		RegionID: a.region, DistrictID: a.district, SchoolID: a.school, IsActive: active,
	}); err != nil {
		return userDBErr(err)
	}
	s.Log.Info("foydalanuvchi o'zgartirildi", "by", u.Username, "id", id, "role_id", a.roleID, "active", active, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /api/users/{id}/password — parolni tiklash (foydalanuvchining barcha sessiyalari yopiladi).
func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	t, row, err := s.existingTarget(r.Context(), id)
	if err != nil {
		return err
	}
	if err := u.CanManageUser(t); err != nil {
		return policyErr(err)
	}
	if _, err := s.setPassword(r.Context(), id, row.Username, b.Password); err != nil {
		return err
	}
	s.Log.Info("parol tiklandi", "by", u.Username, "id", id, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /api/users/{id}
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	t, _, err := s.existingTarget(r.Context(), id)
	if err != nil {
		return err
	}
	if err := u.CanManageUser(t); err != nil {
		return policyErr(err)
	}
	if _, err := s.q().DeleteUser(r.Context(), id); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" {
			return errConflict("Foydalanuvchi tarixda qayd etilgan (masalan, u bergan o'chirish kodlari bor) — o'chirish o'rniga bloklang")
		}
		return err
	}
	s.Log.Info("foydalanuvchi o'chirildi", "by", u.Username, "id", id, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func userDBErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return errConflict("Bu login band — boshqasini tanlang")
		case "23503", "23514":
			return errInvalid("Rol va doira bir-biriga mos emas yoki tanlangan tugun topilmadi")
		}
	}
	return err
}

// ---------------------------------------------------------------- ruxsatlar va rollar

// GET /api/permissions — ruxsatlar katalogi (guruhlar va tavsiflar bilan).
func (s *Server) listPermissions(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
	return writeJSON(w, http.StatusOK, auth.Permissions)
}

type roleItem struct {
	ID          int32             `json:"id"`
	Code        *string           `json:"code"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Level       auth.Level        `json:"level"`
	Permissions []auth.Permission `json:"permissions"`
	IsSystem    bool              `json:"is_system"`
	// Butun tizim bo'yicha sonlar — faqat respublika darajasiga (boshqalar o'z doirasidan tashqarini ko'rmaydi)
	UsersCount       *int32    `json:"users_count"`
	ActiveUsersCount *int32    `json:"active_users_count"`
	UpdatedAt        time.Time `json:"updated_at"`
	CanAssign        bool      `json:"can_assign"` // joriy foydalanuvchi bu rolni bera oladimi
	CanEdit          bool      `json:"can_edit"`   // ruxsatlarini o'zgartira oladimi
	PermsLocked      bool      `json:"perms_locked"`
}

func permList(set map[auth.Permission]bool) []auth.Permission {
	out := make([]auth.Permission, 0, len(set))
	for _, info := range auth.Permissions {
		if set[info.Code] {
			out = append(out, info.Code)
		}
	}
	return out
}

// GET /api/roles
func (s *Server) listRoles(w http.ResponseWriter, r *http.Request, u auth.User) error {
	rows, err := s.q().ListRoles(r.Context())
	if err != nil {
		return err
	}
	items := make([]roleItem, 0, len(rows))
	for _, row := range rows {
		perms := auth.EffectivePermissions(row.Code, row.Permissions)
		code := ""
		if row.Code != nil {
			code = *row.Code
		}
		change := auth.RoleChange{RoleID: row.ID, Code: code, OldPerms: perms, NewPerms: perms, PermsEdit: true}
		items = append(items, roleItem{
			ID: row.ID, Code: row.Code, Name: row.Name, Description: row.Description, Level: auth.Level(row.Level),
			Permissions: permList(perms), IsSystem: row.IsSystem, UpdatedAt: row.UpdatedAt,
			CanAssign:   u.CanAssignRole(auth.Level(row.Level), perms),
			CanEdit:     u.CanChangeRole(change) == nil,
			PermsLocked: code == auth.RoleAdmin,
		})
		if u.Level == auth.LevelRepublic {
			last := &items[len(items)-1]
			last.UsersCount, last.ActiveUsersCount = &row.UsersCount, &row.ActiveUsersCount
		}
	}
	return writeJSON(w, http.StatusOK, items)
}

type roleBody struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Level       auth.Level `json:"level"`
	Permissions []string   `json:"permissions"`
}

func (b *roleBody) validate() (name, desc string, perms []string, err error) {
	name = strings.Join(strings.Fields(b.Name), " ")
	if n := utf8.RuneCountInString(name); n < 3 || n > 60 {
		return "", "", nil, errInvalid("Rol nomi 3–60 belgi bo'lishi kerak")
	}
	desc = strings.TrimSpace(b.Description)
	if utf8.RuneCountInString(desc) > 300 {
		return "", "", nil, errInvalid("Tavsif ko'pi bilan 300 belgi")
	}
	if !b.Level.Valid() {
		return "", "", nil, errInvalid("Darajani tanlang: respublika, viloyat, tuman yoki maktab")
	}
	if b.Permissions == nil {
		b.Permissions = []string{}
	}
	perms, perr := auth.NormalizePermissions(b.Level, b.Permissions)
	if perr != nil {
		return "", "", nil, errInvalid(perr.Error())
	}
	return name, desc, perms, nil
}

func (s *Server) checkRoleName(ctx context.Context, name string, except int32) error {
	taken, err := s.q().RoleNameTaken(ctx, db.RoleNameTakenParams{Name: name, ExceptID: except})
	if err != nil {
		return err
	}
	if taken {
		return errConflict("Bu nomli rol allaqachon bor")
	}
	return nil
}

func permSet(perms []string) map[auth.Permission]bool {
	return auth.EffectivePermissions(nil, perms)
}

// POST /api/roles — qo'shimcha rol.
func (s *Server) createRole(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var b roleBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	name, desc, perms, err := b.validate()
	if err != nil {
		return err
	}
	if err := u.CanChangeRole(auth.RoleChange{NewPerms: permSet(perms), PermsEdit: true}); err != nil {
		return policyErr(err)
	}
	if err := s.checkRoleName(r.Context(), name, 0); err != nil {
		return err
	}
	id, err := s.q().CreateRole(r.Context(), db.CreateRoleParams{Name: name, Description: desc, Level: db.UserRole(b.Level), Permissions: perms})
	if err != nil {
		return err
	}
	s.Log.Info("rol yaratildi", "by", u.Username, "id", id, "name", name, "level", b.Level, "permissions", perms, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusCreated, map[string]int32{"id": id})
}

// PUT /api/roles/{id} — nomi, tavsifi, darajasi (foydalanuvchisi yo'q bo'lsa) va ruxsatlari.
func (s *Server) updateRole(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b roleBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	ctx := r.Context()
	role, err := s.q().GetRole(ctx, id)
	if store.IsNoRows(err) {
		return errNotFound("Rol topilmadi")
	}
	if err != nil {
		return err
	}
	code := ""
	if role.Code != nil {
		code = *role.Code
	}
	oldPerms := auth.EffectivePermissions(role.Code, role.Permissions)
	if b.Permissions == nil && code == auth.RoleAdmin {
		b.Permissions = permStrings(oldPerms) // faqat nomi/tavsifi yuborilgan
	}
	name, desc, perms, err := b.validate()
	if err != nil {
		return err
	}
	// Taqqoslash saqlangan ro'yxat bo'yicha (admin rolining "hammasi" qoidasini chetlab):
	// administrator ruxsatlarini o'zgartirishga urinish jim e'tiborsiz qoldirilmaydi — rad etiladi.
	newPerms := permSet(perms)
	permsEdit := b.Level != auth.Level(role.Level) || !samePerms(oldPerms, newPerms)
	if err := u.CanChangeRole(auth.RoleChange{RoleID: id, Code: code, OldPerms: oldPerms, NewPerms: newPerms, PermsEdit: permsEdit}); err != nil {
		return policyErr(err)
	}
	if b.Level != auth.Level(role.Level) && role.IsSystem {
		return errConflict("Tizim rolining darajasi o'zgarmaydi — kerak bo'lsa yangi rol yarating")
	}
	if b.Level != auth.Level(role.Level) && role.UsersCount > 0 {
		return errConflict("Rolda foydalanuvchilar bor — darajasini o'zgartirib bo'lmaydi (ularning doirasi buziladi)")
	}
	if err := s.checkRoleName(ctx, name, id); err != nil {
		return err
	}
	if err := s.q().UpdateRole(ctx, db.UpdateRoleParams{ID: id, Name: name, Description: desc, Level: db.UserRole(b.Level), Permissions: perms}); err != nil {
		return err
	}
	s.Log.Info("rol o'zgartirildi", "by", u.Username, "id", id, "name", name, "level", b.Level, "permissions", perms, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /api/roles/{id} — faqat qo'shimcha rol va unda foydalanuvchi bo'lmasa.
func (s *Server) deleteRole(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	role, err := s.q().GetRole(r.Context(), id)
	if store.IsNoRows(err) {
		return errNotFound("Rol topilmadi")
	}
	if err != nil {
		return err
	}
	perms := auth.EffectivePermissions(role.Code, role.Permissions)
	if err := u.CanChangeRole(auth.RoleChange{RoleID: id, OldPerms: perms, NewPerms: perms, PermsEdit: true}); err != nil {
		return policyErr(err)
	}
	switch {
	case role.IsSystem:
		return errConflict("Tizim rolini o'chirib bo'lmaydi")
	case role.UsersCount > 0:
		return errConflict("Rolda foydalanuvchilar bor — avval ularga boshqa rol bering")
	}
	n, err := s.q().DeleteRole(r.Context(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return errConflict("Rol o'chirilmadi: unga hozirgina foydalanuvchi biriktirilgan bo'lishi mumkin")
	}
	s.Log.Info("rol o'chirildi", "by", u.Username, "id", id, "name", role.Name, "ip", r.RemoteAddr)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func permStrings(set map[auth.Permission]bool) []string {
	out := []string{}
	for _, p := range permList(set) {
		out = append(out, string(p))
	}
	return out
}

func samePerms(a, b map[auth.Permission]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for p := range a {
		if !b[p] {
			return false
		}
	}
	return true
}
