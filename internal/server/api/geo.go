package api

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
)

// Xarita uchun ma'lumotlar. Chegaralar (GeoJSON) admin panel bilan birga statik fayl
// sifatida beriladi; bu yerda — bazadagi tumanlar, maktablar (koordinatasi bilan) va kompyuterlar.
// Hammasi foydalanuvchi doirasi bilan cheklanadi.

// O'zbekiston atrofidagi to'rtburchak (migratsiyadagi CHECK bilan bir xil).
const (
	minLat, maxLat = 37.0, 46.0
	minLon, maxLon = 55.0, 74.0
)

const (
	maxMapSchools        = 50000 // respublika bo'yicha ham bitta javobda
	maxDeviceSchools     = 500   // bitta so'rovda nechta maktab kompyuterlari
	maxMapDevicesPerCall = 20000
)

type geoDistrict struct {
	ID         int32  `json:"id"`
	RegionID   int16  `json:"region_id"`
	RegionCode string `json:"region_code"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	Schools    int64  `json:"schools"`
	Located    int64  `json:"located"` // nechta maktabning koordinatasi kiritilgan
}

// GET /api/geo/districts[?level=..&id=..] — doiradagi tumanlar (xaritadagi chegaraga bog'lash uchun).
func (s *Server) geoDistricts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	rows, err := s.Pool.Query(r.Context(), `
		SELECT ds.id, ds.region_id, rg.code, ds.code, ds.name,
		       count(sc.id), count(sc.latitude)
		FROM districts ds
		JOIN regions rg ON rg.id = ds.region_id
		LEFT JOIN schools sc ON sc.district_id = ds.id
		WHERE ($1::int2 IS NULL OR ds.region_id = $1)
		  AND ($2::int4 IS NULL OR ds.id = $2)
		  AND ($3::int4 IS NULL OR ds.id = (SELECT district_id FROM schools WHERE id = $3))
		GROUP BY ds.id, rg.code
		ORDER BY ds.region_id, ds.name`, region, district, school)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (geoDistrict, error) {
		var d geoDistrict
		err := row.Scan(&d.ID, &d.RegionID, &d.RegionCode, &d.Code, &d.Name, &d.Schools, &d.Located)
		return d, err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type geoSchool struct {
	ID           int32    `json:"id"`
	DistrictID   int32    `json:"district_id"`
	RegionID     int16    `json:"region_id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	Devices      int64    `json:"devices"`
	Online       int64    `json:"online"`
	NoConnection int64    `json:"no_connection"`
	Offline      int64    `json:"offline"`
	Broken       int64    `json:"broken"`
	OpenAlerts   int64    `json:"open_alerts"` // hal qilinmagan ogohlantirishlar
}

// GET /api/geo/schools[?level=..&id=..] — maktablar: koordinata, kompyuterlarning hozirgi holati va ochiq xavflar soni.
// Koordinatasi kiritilmagan maktablar ham qaytadi (latitude = null) — admin panel ularni
// tuman markazi atrofida "taxminiy" ko'rsatadi va joylashuvni belgilashni taklif qiladi.
func (s *Server) geoSchools(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	rows, err := s.Pool.Query(r.Context(), `
		SELECT sc.id, sc.district_id, ds.region_id, sc.code, sc.name, sc.latitude, sc.longitude,
		       count(d.id),
		       count(d.id) FILTER (WHERE d.status = 'online'),
		       count(d.id) FILTER (WHERE d.status = 'no_connection'),
		       count(d.id) FILTER (WHERE d.status = 'offline'),
		       count(d.id) FILTER (WHERE d.condition = 'broken'),
		       coalesce(max(al.n), 0)
		FROM schools sc
		JOIN districts ds ON ds.id = sc.district_id
		LEFT JOIN devices d ON d.school_id = sc.id AND d.uninstalled_at IS NULL
		LEFT JOIN (
			SELECT school_id, count(*) AS n FROM device_alerts
			WHERE resolved_at IS NULL
			  AND ($1::int2 IS NULL OR region_id = $1)
			  AND ($2::int4 IS NULL OR district_id = $2)
			  AND ($3::int4 IS NULL OR school_id = $3)
			GROUP BY school_id
		) al ON al.school_id = sc.id
		WHERE ($1::int2 IS NULL OR ds.region_id = $1)
		  AND ($2::int4 IS NULL OR sc.district_id = $2)
		  AND ($3::int4 IS NULL OR sc.id = $3)
		GROUP BY sc.id, ds.region_id
		ORDER BY sc.id
		LIMIT $4`, region, district, school, maxMapSchools+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (geoSchool, error) {
		var x geoSchool
		err := row.Scan(&x.ID, &x.DistrictID, &x.RegionID, &x.Code, &x.Name, &x.Latitude, &x.Longitude,
			&x.Devices, &x.Online, &x.NoConnection, &x.Offline, &x.Broken, &x.OpenAlerts)
		return x, err
	})
	if err != nil {
		return err
	}
	truncated := len(items) > maxMapSchools
	if truncated {
		items = items[:maxMapSchools]
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "truncated": truncated})
}

type geoDevice struct {
	ID         string     `json:"id"`
	SchoolID   int32      `json:"school_id"`
	Hostname   string     `json:"hostname"`
	Status     string     `json:"status"`
	Condition  string     `json:"condition"`
	OS         string     `json:"os"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

// GET /api/geo/devices?school=1,2,3 — berilgan maktablardagi kompyuterlar (xarita yaqinlashtirilganda).
// Doiradan tashqaridagi maktablar jimgina tushirib qoldiriladi.
func (s *Server) geoDevices(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ids, err := parseIDList(r.URL.Query().Get("school"), maxDeviceSchools)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return writeJSON(w, http.StatusOK, map[string]any{"items": []geoDevice{}})
	}
	region, district, school := u.Scope().Filter()
	rows, err := s.Pool.Query(r.Context(), `
		SELECT d.id::text, d.school_id, d.hostname, d.status::text, d.condition::text, d.os::text, d.last_seen_at
		FROM devices d
		WHERE d.uninstalled_at IS NULL AND d.school_id = ANY($1)
		  AND ($2::int2 IS NULL OR d.region_id = $2)
		  AND ($3::int4 IS NULL OR d.district_id = $3)
		  AND ($4::int4 IS NULL OR d.school_id = $4)
		ORDER BY d.school_id, d.hostname
		LIMIT $5`, ids, region, district, school, maxMapDevicesPerCall)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (geoDevice, error) {
		var x geoDevice
		err := row.Scan(&x.ID, &x.SchoolID, &x.Hostname, &x.Status, &x.Condition, &x.OS, &x.LastSeenAt)
		return x, err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// PUT /api/geo/schools/{id}/location — maktab koordinatasini belgilash yoki o'chirish (ikkalasi null).
func (s *Server) setSchoolLocation(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil {
		return errNotFound("Maktab topilmadi")
	}
	p, err := s.q().SchoolPath(r.Context(), int32(id))
	if store.IsNoRows(err) {
		return errNotFound("Maktab topilmadi")
	}
	if err != nil {
		return err
	}
	if !u.CanSee(auth.Path{RegionID: int32(p.RegionID), DistrictID: p.DistrictID, SchoolID: p.SchoolID}, auth.LevelSchool) {
		return errForbidden("Bu maktabni o'zgartirishga ruxsat yo'q")
	}
	var body struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if err := validLocation(body.Latitude, body.Longitude); err != nil {
		return err
	}
	if _, err := s.Pool.Exec(r.Context(), `UPDATE schools SET latitude = $2, longitude = $3 WHERE id = $1`,
		int32(id), body.Latitude, body.Longitude); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// validLocation — ikkalasi ham bo'sh yoki ikkalasi ham O'zbekiston atrofida.
func validLocation(lat, lon *float64) error {
	if lat == nil && lon == nil {
		return nil
	}
	if lat == nil || lon == nil {
		return errInvalid("latitude va longitude birga beriladi (yoki ikkalasi ham null)")
	}
	if math.IsNaN(*lat) || math.IsNaN(*lon) || *lat < minLat || *lat > maxLat || *lon < minLon || *lon > maxLon {
		return errInvalid("Koordinata O'zbekiston hududidan tashqarida (kenglik 37–46, uzunlik 55–74)")
	}
	return nil
}

// parseIDList — "1,2,3" -> []int32 (takrorlar olib tashlanadi), ko'pi bilan max ta.
func parseIDList(raw string, max int) ([]int32, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > max {
		return nil, errInvalid("Juda ko'p maktab so'raldi (ko'pi bilan " + strconv.Itoa(max) + " ta)")
	}
	seen := make(map[int32]bool, len(parts))
	ids := make([]int32, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseInt(strings.TrimSpace(p), 10, 32)
		if err != nil || v <= 0 {
			return nil, errInvalid("school: vergul bilan ajratilgan musbat sonlar")
		}
		if !seen[int32(v)] {
			seen[int32(v)] = true
			ids = append(ids, int32(v))
		}
	}
	return ids, nil
}
