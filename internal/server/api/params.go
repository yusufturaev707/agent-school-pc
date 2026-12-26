package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Tashkent — ko'rsatish va "vaqt zonasiz" kelgan vaqtlar uchun zona (DB'da hamma narsa UTC).
var Tashkent = mustLoadLocation("Asia/Tashkent")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		// cmd/server `time/tzdata` ni import qiladi, shuning uchun bu yerga yetib kelmaydi
		return time.FixedZone("UTC+5", 5*60*60)
	}
	return loc
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04",
	"2006-01-02",
}

// parseTime — ISO 8601. Vaqt zonasi ko'rsatilmagan bo'lsa — Toshkent vaqti.
func parseTime(s string) (time.Time, bool) {
	for i, layout := range timeLayouts {
		var t time.Time
		var err error
		if i == 0 {
			t, err = time.Parse(layout, s)
		} else {
			t, err = time.ParseInLocation(layout, s, Tashkent)
		}
		if err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseRange — `from` va `to` parametrlari. maxDays > 0 bo'lsa oraliq shundan oshmasligi kerak.
func parseRange(r *http.Request, maxDays int) (time.Time, time.Time, error) {
	q := r.URL.Query()
	from, ok1 := parseTime(q.Get("from"))
	to, ok2 := parseTime(q.Get("to"))
	if !ok1 || !ok2 {
		return from, to, errInvalid("`from` va `to` parametrlari ISO 8601 formatida kerak")
	}
	if !to.After(from) {
		return from, to, errInvalid("`to` `from` dan katta bo'lishi kerak")
	}
	// Faqat to'liq kunlar sanaladi (qisman kun hisobga olinmaydi): ular maxDays'dan oshmasin
	if maxDays > 0 && int(to.Sub(from)/(24*time.Hour)) > maxDays {
		return from, to, errInvalid("Oraliq " + strconv.Itoa(maxDays) + " kundan oshmasin")
	}
	return from, to, nil
}

// intParam — butun sonli query parametri: bo'sh bo'lsa def, [lo, hi] dan tashqari — 422.
func intParam(r *http.Request, name string, def, lo, hi int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, errInvalid(name + " " + strconv.Itoa(lo) + ".." + strconv.Itoa(hi) + " oralig'idagi butun son bo'lishi kerak")
	}
	return n, nil
}

func boolParam(r *http.Request, name string) bool {
	v, _ := strconv.ParseBool(r.URL.Query().Get(name))
	return v
}

func pathInt(r *http.Request, name string) (int32, error) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 32)
	if err != nil {
		return 0, errNotFound("Topilmadi")
	}
	return int32(n), nil
}

// ---------------------------------------------------------------- scope (RBAC)

// scope — `?level=district&id=41` ni o'qib, foydalanuvchiga ruxsat borligini tekshiradi.
// Parametr berilmasa — foydalanuvchining o'z doirasi.
func (s *Server) scope(r *http.Request, u auth.User) (auth.Scope, error) {
	q := r.URL.Query()
	raw := q.Get("level")
	if raw == "" {
		return u.Scope(), nil
	}
	level := auth.Level(raw)
	if !level.Valid() {
		return auth.Scope{}, errInvalid("level: republic | region | district | school")
	}
	sc := auth.Scope{Level: level}
	if level != auth.LevelRepublic {
		id, err := strconv.ParseInt(q.Get("id"), 10, 32)
		if err != nil {
			return sc, errInvalid("id parametri kerak")
		}
		sc.ID = int32(id)
	}
	path, ok, err := nodePath(r.Context(), s.q(), sc)
	if err != nil {
		return sc, err
	}
	if !ok {
		return sc, errNotFound("Bunday tugun yo'q")
	}
	if !u.CanSee(path, level) {
		return sc, errForbidden("Bu ma'lumotni ko'rishga ruxsat yo'q")
	}
	return sc, nil
}

// nodePath — tugunning to'liq yo'li (region, district, school). ok=false — tugun mavjud emas.
func nodePath(ctx context.Context, q *db.Queries, sc auth.Scope) (auth.Path, bool, error) {
	var p auth.Path
	var err error
	switch sc.Level {
	case auth.LevelRepublic:
		return p, true, nil
	case auth.LevelRegion:
		var id int16
		id, err = q.RegionPath(ctx, int16(sc.ID))
		p.RegionID = int32(id)
	case auth.LevelDistrict:
		var row db.DistrictPathRow
		row, err = q.DistrictPath(ctx, sc.ID)
		p.RegionID, p.DistrictID = int32(row.RegionID), row.DistrictID
	case auth.LevelSchool:
		var row db.SchoolPathRow
		row, err = q.SchoolPath(ctx, sc.ID)
		p.RegionID, p.DistrictID, p.SchoolID = int32(row.RegionID), row.DistrictID, row.SchoolID
	}
	if store.IsNoRows(err) {
		return p, false, nil
	}
	return p, err == nil, err
}

// ---------------------------------------------------------------- kompyuter

type deviceFunc func(w http.ResponseWriter, r *http.Request, u auth.User, d db.GetDeviceRow) error

// device — {id} bo'yicha kompyuterni o'qiydi va foydalanuvchi uni ko'ra olishini (doira) hamda
// `perms` dan kamida bittasiga egaligini tekshiradi.
func (s *Server) device(fn deviceFunc, perms ...auth.Permission) http.HandlerFunc {
	return s.perm(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := store.ParseUUID(r.PathValue("id"))
		if err != nil {
			return errNotFound("Kompyuter topilmadi")
		}
		d, err := s.q().GetDevice(r.Context(), id)
		if store.IsNoRows(err) {
			return errNotFound("Kompyuter topilmadi")
		}
		if err != nil {
			return err
		}
		path := auth.Path{RegionID: int32(d.RegionID), DistrictID: d.DistrictID, SchoolID: d.SchoolID}
		if !u.CanSee(path, auth.LevelSchool) {
			return errForbidden("Bu kompyuterni ko'rishga ruxsat yo'q")
		}
		return fn(w, r, u, d)
	}, perms...)
}
