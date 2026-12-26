package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

/*
 * Tuzilmani boshqarish (CRUD): viloyat → tuman → maktab.
 *
 * Huquqlar — "ota tugun foydalanuvchi doirasida bo'lsa, uning bolalarini boshqarishi mumkin":
 *   viloyat  qo'shish/tahrirlash/o'chirish — faqat respublika admini;
 *   tuman    — respublika admini yoki shu viloyat admini;
 *   maktab   — respublika, shu viloyat yoki shu tuman admini.
 *   Maktab admini tuzilmani o'zgartira olmaydi (faqat o'z maktabi joylashuvini — /api/geo).
 *
 * O'chirish: ichida tuman/maktab, kompyuter yoki foydalanuvchi bo'lsa — rad etiladi (409).
 * Avval ularni ko'chirish yoki o'chirish kerak — tasodifan ma'lumot yo'qotilmasin.
 *
 * Ko'chirish: maktab boshqa tumanga (yoki tuman boshqa viloyatga) ko'chirilsa, kompyuterlardagi
 * denormalizatsiya qilingan district_id / region_id ham shu tranzaksiyada yangilanadi.
 * Hozir ulangan agentlar yangi yo'lni keyingi qayta ulanishda oladi (jonli lentada bir muddat
 * eski hudud ostida ko'rinishi mumkin; statistika esa darhol to'g'ri).
 */

// errConflict — 409: amalni bajarib bo'lmaydi (takroriy kod, ichida ma'lumot bor ...).
func errConflict(msg string) error { return &httpError{http.StatusConflict, msg} }

var (
	regionCodeRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,15}$`) // xaritada viloyatni shu kod bilan topamiz: "andijon"
	districtCodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,15}$`)
	schoolCodeRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)
)

// orgItem — ro'yxatdagi bitta tugun va uning ichidagilar soni.
type orgItem struct {
	ID         int32    `json:"id"`
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	RegionID   *int32   `json:"region_id,omitempty"`
	DistrictID *int32   `json:"district_id,omitempty"`
	Latitude   *float64 `json:"latitude,omitempty"`
	Longitude  *float64 `json:"longitude,omitempty"`
	Children   int64    `json:"children"` // viloyat — tumanlar, tuman — maktablar soni
	Schools    int64    `json:"schools"`
	Devices    int64    `json:"devices"`
	Users      int64    `json:"users"`
}

// GET /api/org/children?level=&id= — tugunning bolalari (ro'yxat) va foydalanuvchi ular ustida nima qila olishi.
func (s *Server) orgChildren(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var (
		sql  string
		args []any
	)
	switch sc.Level {
	case auth.LevelRepublic:
		sql = `SELECT r.id, r.code, r.name, NULL::int, NULL::int, NULL::float8, NULL::float8,
		         (SELECT count(*) FROM districts d WHERE d.region_id = r.id),
		         (SELECT count(*) FROM schools s JOIN districts d ON d.id = s.district_id WHERE d.region_id = r.id),
		         (SELECT count(*) FROM devices v WHERE v.region_id = r.id),
		         (SELECT count(*) FROM users x WHERE x.region_id = r.id)
		       FROM regions r ORDER BY r.name`
	case auth.LevelRegion:
		sql = `SELECT d.id, d.code, d.name, d.region_id::int, NULL::int, NULL::float8, NULL::float8,
		         (SELECT count(*) FROM schools s WHERE s.district_id = d.id),
		         (SELECT count(*) FROM schools s WHERE s.district_id = d.id),
		         (SELECT count(*) FROM devices v WHERE v.district_id = d.id),
		         (SELECT count(*) FROM users x WHERE x.district_id = d.id)
		       FROM districts d WHERE d.region_id = $1 ORDER BY d.name`
		args = []any{int16(sc.ID)}
	case auth.LevelDistrict:
		sql = `SELECT s.id, s.code, s.name, NULL::int, s.district_id, s.latitude, s.longitude,
		         0, 0,
		         (SELECT count(*) FROM devices v WHERE v.school_id = s.id),
		         (SELECT count(*) FROM users x WHERE x.school_id = s.id)
		       FROM schools s WHERE s.district_id = $1 ORDER BY s.name`
		args = []any{sc.ID}
	default:
		return writeJSON(w, http.StatusOK, map[string]any{"level": nil, "items": []orgItem{}, "can_manage": false})
	}
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (orgItem, error) {
		var it orgItem
		err := row.Scan(&it.ID, &it.Code, &it.Name, &it.RegionID, &it.DistrictID, &it.Latitude, &it.Longitude,
			&it.Children, &it.Schools, &it.Devices, &it.Users)
		return it, err
	})
	if err != nil {
		return err
	}
	path, _, err := nodePath(ctx, s.q(), sc)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"level":      sc.Level.Child(),
		"items":      items,
		"can_manage": canManage(u, path, sc.Level), // bu tugun ichida qo'shish/tahrirlash/o'chirish mumkinmi
	})
}

// canManage — foydalanuvchi `level` darajasidagi tugun (yo'li `p`) ichidagi bolalarni boshqara oladimi.
// "org.manage" ruxsati kerak; maktab darajasidagi foydalanuvchi hech narsani boshqarmaydi
// (maktabning bolasi yo'q); qolganlar — faqat o'z doirasidagi tugunlar ichida.
func canManage(u auth.User, p auth.Path, level auth.Level) bool {
	if !u.Can(auth.PermOrgManage) || u.Level == auth.LevelSchool || level == auth.LevelSchool {
		return false
	}
	return u.CanSee(p, level)
}

// ---------------------------------------------------------------- kiritilgan qiymatlarni tekshirish

type orgBody struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	RegionID   *int32   `json:"region_id"`   // tuman uchun
	DistrictID *int32   `json:"district_id"` // maktab uchun
	Latitude   *float64 `json:"latitude"`    // maktab yaratishda (ixtiyoriy)
	Longitude  *float64 `json:"longitude"`
}

func (b *orgBody) clean(codeRe *regexp.Regexp, codeHint string) error {
	b.Code = strings.TrimSpace(b.Code)
	b.Name = strings.Join(strings.Fields(b.Name), " ") // ortiqcha bo'shliqlar olib tashlanadi
	if !codeRe.MatchString(b.Code) {
		return errInvalid("Kod noto'g'ri: " + codeHint)
	}
	if n := utf8.RuneCountInString(b.Name); n < 2 || n > 200 {
		return errInvalid("Nomi 2–200 belgi bo'lishi kerak")
	}
	for _, c := range b.Name {
		if unicode.IsControl(c) {
			return errInvalid("Nomida ruxsat etilmagan belgi bor")
		}
	}
	return nil
}

// dbErr — PostgreSQL cheklov xatolarini foydalanuvchiga tushunarli xabarga aylantiradi.
func dbErr(err error, what string) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			return errConflict(fmt.Sprintf("Bu kod bilan %s allaqachon bor — boshqa kod tanlang", what))
		case "23503": // foreign_key_violation
			return errConflict(fmt.Sprintf("%s boshqa yozuvlarga bog'langan — o'chirib bo'lmaydi", what))
		}
	}
	return err
}

func pathID(r *http.Request) (int32, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		return 0, errNotFound("Topilmadi")
	}
	return int32(id), nil
}

func (s *Server) audit(r *http.Request, u auth.User, action, what string, id int32, name string) {
	s.Log.Info("tuzilma o'zgardi", "user", u.Username, "action", action, "what", what, "id", id, "name", name, "ip", r.RemoteAddr)
}

// ---------------------------------------------------------------- viloyatlar (faqat respublika)

const regionCodeHint = "kichik lotin harflari, raqam, _ yoki - (masalan: andijon), 16 belgigacha"

func (s *Server) createRegion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !canManage(u, auth.Path{}, auth.LevelRepublic) {
		return errForbidden("Viloyatni faqat respublika admini qo'sha oladi")
	}
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if err := b.clean(regionCodeRe, regionCodeHint); err != nil {
		return err
	}
	var id int32
	err := s.Pool.QueryRow(r.Context(), `INSERT INTO regions (code, name) VALUES ($1, $2) RETURNING id`, b.Code, b.Name).Scan(&id)
	if err != nil {
		return dbErr(err, "viloyat")
	}
	s.audit(r, u, "create", "region", id, b.Name)
	return writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) updateRegion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !canManage(u, auth.Path{}, auth.LevelRepublic) {
		return errForbidden("Viloyatni faqat respublika admini o'zgartira oladi")
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if err := b.clean(regionCodeRe, regionCodeHint); err != nil {
		return err
	}
	tag, err := s.Pool.Exec(r.Context(), `UPDATE regions SET code = $2, name = $3 WHERE id = $1`, int16(id), b.Code, b.Name)
	if err != nil {
		return dbErr(err, "viloyat")
	}
	if tag.RowsAffected() == 0 {
		return errNotFound("Viloyat topilmadi")
	}
	s.audit(r, u, "update", "region", id, b.Name)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) deleteRegion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !canManage(u, auth.Path{}, auth.LevelRepublic) {
		return errForbidden("Viloyatni faqat respublika admini o'chira oladi")
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return s.deleteNode(w, r, u, "region", id, `
		SELECT r.name,
		       (SELECT count(*) FROM districts d WHERE d.region_id = r.id),
		       (SELECT count(*) FROM devices v WHERE v.region_id = r.id),
		       (SELECT count(*) FROM users x WHERE x.region_id = r.id)
		FROM regions r WHERE r.id = $1`, `DELETE FROM regions WHERE id = $1`, "tuman")
}

// ---------------------------------------------------------------- tumanlar

const districtCodeHint = "lotin harflari, raqam, _ . - (masalan: SOATO kodi 1703202), 16 belgigacha"

// districtPath — tumanning yo'li (viloyat). ok=false — tuman yo'q.
func (s *Server) districtPath(ctx context.Context, id int32) (auth.Path, bool, error) {
	var region int16
	err := s.Pool.QueryRow(ctx, `SELECT region_id FROM districts WHERE id = $1`, id).Scan(&region)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Path{}, false, nil
	}
	return auth.Path{RegionID: int32(region), DistrictID: id}, err == nil, err
}

func (s *Server) regionExists(ctx context.Context, id int32) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM regions WHERE id = $1)`, int16(id)).Scan(&ok)
	return ok, err
}

func (s *Server) createDistrict(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if b.RegionID == nil {
		return errInvalid("region_id kerak")
	}
	if err := b.clean(districtCodeRe, districtCodeHint); err != nil {
		return err
	}
	ok, err := s.regionExists(r.Context(), *b.RegionID)
	if err != nil {
		return err
	}
	if !ok {
		return errInvalid("Bunday viloyat yo'q")
	}
	if !canManage(u, auth.Path{RegionID: *b.RegionID}, auth.LevelRegion) {
		return errForbidden("Bu viloyatga tuman qo'shishga ruxsat yo'q")
	}
	var id int32
	err = s.Pool.QueryRow(r.Context(), `INSERT INTO districts (region_id, code, name) VALUES ($1, $2, $3) RETURNING id`,
		int16(*b.RegionID), b.Code, b.Name).Scan(&id)
	if err != nil {
		return dbErr(err, "bu viloyatda tuman")
	}
	s.audit(r, u, "create", "district", id, b.Name)
	return writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) updateDistrict(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	cur, ok, err := s.districtPath(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound("Tuman topilmadi")
	}
	if !canManage(u, cur, auth.LevelRegion) {
		return errForbidden("Bu tumanni o'zgartirishga ruxsat yo'q")
	}
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if err := b.clean(districtCodeRe, districtCodeHint); err != nil {
		return err
	}
	target := cur.RegionID
	if b.RegionID != nil && *b.RegionID != cur.RegionID {
		// Boshqa viloyatga ko'chirish — ikkala viloyat ham doirada bo'lishi kerak (amalda: respublika admini)
		if ok, err := s.regionExists(ctx, *b.RegionID); err != nil {
			return err
		} else if !ok {
			return errInvalid("Bunday viloyat yo'q")
		}
		if !canManage(u, auth.Path{RegionID: *b.RegionID}, auth.LevelRegion) {
			return errForbidden("Tumanni bu viloyatga ko'chirishga ruxsat yo'q")
		}
		target = *b.RegionID
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Commit'dan keyin Rollback hech narsa qilmaydi
	if _, err := tx.Exec(ctx, `UPDATE districts SET region_id = $2, code = $3, name = $4 WHERE id = $1`,
		id, int16(target), b.Code, b.Name); err != nil {
		return dbErr(err, "bu viloyatda tuman")
	}
	moved := int64(0)
	if target != cur.RegionID {
		tag, err := tx.Exec(ctx, `UPDATE devices SET region_id = $2 WHERE district_id = $1`, id, int16(target))
		if err != nil {
			return err
		}
		moved = tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.audit(r, u, "update", "district", id, b.Name)
	return writeJSON(w, http.StatusOK, map[string]any{"ok": true, "moved_devices": moved})
}

func (s *Server) deleteDistrict(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	cur, ok, err := s.districtPath(r.Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound("Tuman topilmadi")
	}
	if !canManage(u, cur, auth.LevelRegion) {
		return errForbidden("Bu tumanni o'chirishga ruxsat yo'q")
	}
	return s.deleteNode(w, r, u, "district", id, `
		SELECT d.name,
		       (SELECT count(*) FROM schools s WHERE s.district_id = d.id),
		       (SELECT count(*) FROM devices v WHERE v.district_id = d.id),
		       (SELECT count(*) FROM users x WHERE x.district_id = d.id)
		FROM districts d WHERE d.id = $1`, `DELETE FROM districts WHERE id = $1`, "maktab")
}

// ---------------------------------------------------------------- maktablar

const schoolCodeHint = "lotin harflari, raqam, _ . - (masalan: AND-001), 32 belgigacha"

func (s *Server) createSchool(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if b.DistrictID == nil {
		return errInvalid("district_id kerak")
	}
	if err := b.clean(schoolCodeRe, schoolCodeHint); err != nil {
		return err
	}
	if err := validLocation(b.Latitude, b.Longitude); err != nil {
		return err
	}
	ctx := r.Context()
	p, ok, err := s.districtPath(ctx, *b.DistrictID)
	if err != nil {
		return err
	}
	if !ok {
		return errInvalid("Bunday tuman yo'q")
	}
	if !canManage(u, p, auth.LevelDistrict) {
		return errForbidden("Bu tumanga maktab qo'shishga ruxsat yo'q")
	}
	var id int32
	err = s.Pool.QueryRow(ctx, `INSERT INTO schools (district_id, code, name, latitude, longitude) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		*b.DistrictID, b.Code, b.Name, b.Latitude, b.Longitude).Scan(&id)
	if err != nil {
		return dbErr(err, "bu tumanda maktab")
	}
	s.audit(r, u, "create", "school", id, b.Name)
	return writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// schoolPath — maktabning yo'li (viloyat, tuman). ok=false — maktab yo'q.
func (s *Server) schoolPath(ctx context.Context, id int32) (auth.Path, bool, error) {
	p, err := s.q().SchoolPath(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Path{}, false, nil
	}
	if err != nil {
		return auth.Path{}, false, err
	}
	return auth.Path{RegionID: int32(p.RegionID), DistrictID: p.DistrictID, SchoolID: p.SchoolID}, true, nil
}

// PUT /api/org/schools/{id} — nomi, kodi; district_id boshqa bo'lsa — boshqa tumanga ko'chirish.
// Joylashuv (koordinata) alohida: PUT /api/geo/schools/{id}/location.
func (s *Server) updateSchool(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	cur, ok, err := s.schoolPath(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound("Maktab topilmadi")
	}
	if !canManage(u, cur, auth.LevelDistrict) {
		return errForbidden("Bu maktabni o'zgartirishga ruxsat yo'q")
	}
	var b orgBody
	if err := readJSON(w, r, &b); err != nil {
		return err
	}
	if err := b.clean(schoolCodeRe, schoolCodeHint); err != nil {
		return err
	}
	target := cur
	if b.DistrictID != nil && *b.DistrictID != cur.DistrictID {
		p, ok, err := s.districtPath(ctx, *b.DistrictID)
		if err != nil {
			return err
		}
		if !ok {
			return errInvalid("Bunday tuman yo'q")
		}
		if !canManage(u, p, auth.LevelDistrict) {
			return errForbidden("Maktabni bu tumanga ko'chirishga ruxsat yo'q")
		}
		target = p
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE schools SET district_id = $2, code = $3, name = $4 WHERE id = $1`,
		id, target.DistrictID, b.Code, b.Name); err != nil {
		return dbErr(err, "bu tumanda maktab")
	}
	moved := int64(0)
	if target.DistrictID != cur.DistrictID {
		tag, err := tx.Exec(ctx, `UPDATE devices SET district_id = $2, region_id = $3 WHERE school_id = $1`,
			id, target.DistrictID, int16(target.RegionID))
		if err != nil {
			return err
		}
		moved = tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.audit(r, u, "update", "school", id, b.Name)
	return writeJSON(w, http.StatusOK, map[string]any{"ok": true, "moved_devices": moved})
}

func (s *Server) deleteSchool(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	cur, ok, err := s.schoolPath(r.Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound("Maktab topilmadi")
	}
	if !canManage(u, cur, auth.LevelDistrict) {
		return errForbidden("Bu maktabni o'chirishga ruxsat yo'q")
	}
	return s.deleteNode(w, r, u, "school", id, `
		SELECT s.name, 0,
		       (SELECT count(*) FROM devices v WHERE v.school_id = s.id),
		       (SELECT count(*) FROM users x WHERE x.school_id = s.id)
		FROM schools s WHERE s.id = $1`, `DELETE FROM schools WHERE id = $1`, "")
}

// deleteNode — ichi bo'sh bo'lsagina o'chiradi; aks holda nima xalaqit berayotganini aytadi.
// Tekshiruv bilan o'chirish orasida kimdir kompyuter qo'shsa ham — bazadagi FK cheklovi o'chirishga yo'l qo'ymaydi.
func (s *Server) deleteNode(w http.ResponseWriter, r *http.Request, u auth.User, what string, id int32, countSQL, deleteSQL, childName string) error {
	ctx := r.Context()
	var (
		name                     string
		children, devices, users int64
	)
	err := s.Pool.QueryRow(ctx, countSQL, id).Scan(&name, &children, &devices, &users)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound("Topilmadi")
	}
	if err != nil {
		return err
	}
	var busy []string
	if children > 0 {
		busy = append(busy, fmt.Sprintf("%d ta %s", children, childName))
	}
	if devices > 0 {
		busy = append(busy, fmt.Sprintf("%d ta kompyuter", devices))
	}
	if users > 0 {
		busy = append(busy, fmt.Sprintf("%d ta foydalanuvchi", users))
	}
	if len(busy) > 0 {
		return errConflict(fmt.Sprintf("«%s» ichida %s bor — avval ularni boshqa joyga ko'chiring yoki o'chiring", name, strings.Join(busy, ", ")))
	}
	if _, err := s.Pool.Exec(ctx, deleteSQL, id); err != nil {
		return dbErr(err, "Yozuv")
	}
	s.audit(r, u, "delete", what, id, name)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
