package auth

// Ierarxik ko'rinish doirasi (scope) va RBAC.
//
//	Scope{Level: "republic"}          -> butun respublika
//	Scope{Level: "region", ID: 3}     -> 3-viloyat
//	Scope{Level: "district", ID: 41}  -> 41-tuman
//	Scope{Level: "school", ID: 1205}  -> 1205-maktab
//
// Foydalanuvchi faqat o'z doirasidagi yoki undan pastdagi tugunlarni ko'ra oladi:
// tuman admini o'z tumanini va uning maktablarini ko'radi, qo'shni tumanni — yo'q.

type Level string

const (
	LevelRepublic Level = "republic"
	LevelRegion   Level = "region"
	LevelDistrict Level = "district"
	LevelSchool   Level = "school"
)

var levelRank = map[Level]int{LevelRepublic: 0, LevelRegion: 1, LevelDistrict: 2, LevelSchool: 3}

// Valid — ma'lum darajami.
func (l Level) Valid() bool { _, ok := levelRank[l]; return ok }

// Within — `l` darajasi `top` darajasiga teng yoki undan quyimi (respublika > viloyat > tuman > maktab).
func (l Level) Within(top Level) bool { return levelRank[l] >= levelRank[top] }

// Child — bevosita quyi daraja (drill-down): respublika -> viloyat -> tuman -> maktab.
// Maktabning bolasi yo'q — bo'sh qator.
func (l Level) Child() Level {
	switch l {
	case LevelRepublic:
		return LevelRegion
	case LevelRegion:
		return LevelDistrict
	case LevelDistrict:
		return LevelSchool
	}
	return ""
}

// Path — tugunning to'liq yo'li. Darajadan yuqoridagi maydonlar to'ldirilgan, qolgani 0.
type Path struct {
	RegionID   int32
	DistrictID int32
	SchoolID   int32
}

// Scope — so'rov qaysi tugun bo'yicha ishlayapti.
type Scope struct {
	Level Level
	ID    int32 // respublika uchun 0
}

// Filter — SQL so'rovlaridagi nullable filtrlar (sqlc.narg): faqat bittasi to'ldiriladi.
func (s Scope) Filter() (region *int16, district, school *int32) {
	switch s.Level {
	case LevelRegion:
		v := int16(s.ID)
		region = &v
	case LevelDistrict:
		v := s.ID
		district = &v
	case LevelSchool:
		v := s.ID
		school = &v
	}
	return
}

// User — joriy (tizimga kirgan) foydalanuvchi.
//
// Level — QAYERNI ko'radi (roldan olinadi) va region_id/district_id/school_id bilan birga doirani beradi.
// Role va Permissions — o'sha doirada NIMA qila oladi.
type User struct {
	ID          int32        `json:"id"`
	Username    string       `json:"username"`
	FullName    string       `json:"full_name"`
	Level       Level        `json:"level"`
	Role        RoleRef      `json:"role"`
	Permissions []Permission `json:"permissions"`
	RegionID    *int16       `json:"region_id"`
	DistrictID  *int32       `json:"district_id"`
	SchoolID    *int32       `json:"school_id"`

	perms map[Permission]bool
}

// RoleRef — foydalanuvchi roli (qisqa).
type RoleRef struct {
	ID   int32   `json:"id"`
	Code *string `json:"code"` // tizim rollari uchun; qo'shimcha rollarda null
	Name string  `json:"name"`
}

// WithPermissions — ruxsatlar to'plamini o'rnatadi (JSON uchun katalog tartibidagi ro'yxat ham).
func (u User) WithPermissions(set map[Permission]bool) User {
	u.perms = set
	u.Permissions = make([]Permission, 0, len(set))
	for _, info := range Permissions {
		if set[info.Code] {
			u.Permissions = append(u.Permissions, info.Code)
		}
	}
	return u
}

// Scope — foydalanuvchining o'z doirasi.
func (u User) Scope() Scope {
	switch u.Level {
	case LevelRegion:
		return Scope{Level: LevelRegion, ID: int32(deref16(u.RegionID))}
	case LevelDistrict:
		return Scope{Level: LevelDistrict, ID: deref32(u.DistrictID)}
	case LevelSchool:
		return Scope{Level: LevelSchool, ID: deref32(u.SchoolID)}
	}
	return Scope{Level: LevelRepublic}
}

// CanSee — `level` darajasidagi, yo'li `p` bo'lgan tugun foydalanuvchi doirasi ichidami?
func (u User) CanSee(p Path, level Level) bool {
	if u.Level == LevelRepublic {
		return true
	}
	if levelRank[level] < levelRank[u.Level] {
		return false // tuman admini viloyat statistikasini ko'ra olmaydi
	}
	switch u.Level {
	case LevelRegion:
		return u.RegionID != nil && p.RegionID == int32(*u.RegionID)
	case LevelDistrict:
		return u.DistrictID != nil && p.DistrictID == *u.DistrictID
	case LevelSchool:
		return u.SchoolID != nil && p.SchoolID == *u.SchoolID
	}
	return false
}

func deref16(p *int16) int16 {
	if p == nil {
		return 0
	}
	return *p
}

func deref32(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}
