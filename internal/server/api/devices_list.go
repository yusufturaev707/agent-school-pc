package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/yusufturaev707/agent-school-pc/internal/server/analytics"
	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
)

// deviceRow — Kompyuterlar ro'yxati qatori: holat, joylashuv va uskuna profili.
// Uskuna maydonlari bo'sh / null — agent hali ma'lumot yubormagan (eski versiya yoki yangi kompyuter).
type deviceRow struct {
	ID           pgtype.UUID `json:"id"`
	Hostname     string      `json:"hostname"`
	Os           string      `json:"os"`
	OsVersion    *string     `json:"os_version"`
	AgentVersion *string     `json:"agent_version"`
	Condition    string      `json:"condition"`
	Status       string      `json:"status"`
	LastSeenAt   *time.Time  `json:"last_seen_at"`
	SchoolID     int32       `json:"school_id"`
	SchoolName   string      `json:"school_name"`
	DistrictName string      `json:"district_name"`
	RegionName   string      `json:"region_name"`
	Latitude     *float64    `json:"latitude"`
	Longitude    *float64    `json:"longitude"`

	CPUVendor string `json:"cpu_vendor"`
	CPUGen    string `json:"cpu_gen"`
	CPUModel  string `json:"cpu_model"`
	GPUModel  string `json:"gpu_model"`
	GPUType   string `json:"gpu_type"`
	RAMGB     *int32 `json:"ram_gb"`
	RAMType   string `json:"ram_type"`
	DiskType  string `json:"disk_type"`
	DiskGB    *int32 `json:"disk_gb"`
	HasCamera *bool  `json:"has_camera"`

	// Tarmoq: faol karta (agent yuboradi) va server ko'rgan tashqi manzil. null — hali aniqlanmagan.
	LocalIP  *string `json:"local_ip"`
	PublicIP *string `json:"public_ip"`
	MAC      *string `json:"mac"`
}

// Saralash: URL qiymati -> ORDER BY (oxirida har doim id — sahifalar barqaror bo'lsin).
var deviceSorts = map[string]string{
	"":          "sc.name, d.hostname",
	"school":    "sc.name, d.hostname",
	"hostname":  "d.hostname",
	"last_seen": "d.last_seen_at DESC NULLS LAST",
	"cpu":       "hp.cpu_vendor NULLS LAST, hp.cpu_gen_sort DESC NULLS LAST, hp.cpu_model",
	"ram":       "hp.ram_gb DESC NULLS LAST",
	"disk":      "hp.disk_gb DESC NULLS LAST",
	"ip":        "d.local_ip::inet NULLS LAST",
}

const (
	maxPageSize   = 200
	maxExportRows = 50_000 // CSV eksport (export=1) — bitta so'rovda ko'pi bilan
)

// deviceFilter — URL'dan filtrlar: har bir faset o'z nomi bilan, bir necha marta takrorlanishi mumkin
// (?cpu_vendor=Intel&cpu_vendor=AMD&ram_size=8). Doira (level/id) foydalanuvchi huquqi bilan tekshiriladi.
func (s *Server) deviceFilter(r *http.Request, u auth.User) (analytics.DeviceFilter, error) {
	sc, err := s.scope(r, u)
	if err != nil {
		return analytics.DeviceFilter{}, err
	}
	q := r.URL.Query()
	f := analytics.DeviceFilter{Filters: map[string][]string{}, Search: strings.TrimSpace(q.Get("q")), Scope: analyticsScope(sc)}
	for _, id := range analytics.DeviceFacets {
		var vals []string
		for _, v := range q[id] {
			if v = strings.TrimSpace(v); v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) > 0 {
			f.Filters[id] = vals
		}
	}
	if err := f.Validate(); err != nil {
		return f, analyticsErr(err)
	}
	return f, nil
}

// GET /api/devices — kompyuterlar ro'yxati: ko'p qiymatli filtrlar, qidiruv, saralash, sahifalash.
// export=1 — CSV uchun bitta sahifada ko'pi bilan 50 000 qator.
func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, u auth.User) error {
	f, err := s.deviceFilter(r, u)
	if err != nil {
		return err
	}
	limit := maxPageSize
	if r.URL.Query().Get("export") == "1" {
		limit = maxExportRows
	}
	page, err := intParam(r, "page", 1, 1, 1_000_000)
	if err != nil {
		return err
	}
	pageSize, err := intParam(r, "page_size", 50, 1, limit)
	if err != nil {
		return err
	}
	order, ok := deviceSorts[r.URL.Query().Get("sort")]
	if !ok {
		return errInvalid("sort: school | hostname | last_seen | cpu | ram | disk | ip")
	}

	where, args := f.DeviceSQL()
	from := `FROM devices d
	JOIN schools sc ON sc.id = d.school_id
	JOIN districts ds ON ds.id = d.district_id
	JOIN regions r ON r.id = d.region_id
	LEFT JOIN device_hw_profile hp ON hp.device_id = d.id
	WHERE ` + where

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var total int64
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) "+from, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.Pool.Query(ctx, `SELECT d.id, d.hostname, d.os::text, d.os_version, d.agent_version, d.condition::text,
		d.status::text, d.last_seen_at, sc.id, sc.name, ds.name, r.name, sc.latitude, sc.longitude,
		coalesce(hp.cpu_vendor, ''), coalesce(hp.cpu_gen, ''), coalesce(hp.cpu_model, ''), coalesce(hp.gpu_model, ''),
		coalesce(hp.gpu_type, ''), hp.ram_gb, coalesce(hp.ram_type, ''), coalesce(hp.disk_type, ''), hp.disk_gb, hp.has_camera,
		d.local_ip, d.public_ip, d.mac
		`+from+`
		ORDER BY `+order+`, d.id
		LIMIT `+strconv.Itoa(pageSize)+` OFFSET `+strconv.Itoa((page-1)*pageSize), args...)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (deviceRow, error) {
		var d deviceRow
		err := row.Scan(&d.ID, &d.Hostname, &d.Os, &d.OsVersion, &d.AgentVersion, &d.Condition,
			&d.Status, &d.LastSeenAt, &d.SchoolID, &d.SchoolName, &d.DistrictName, &d.RegionName, &d.Latitude, &d.Longitude,
			&d.CPUVendor, &d.CPUGen, &d.CPUModel, &d.GPUModel, &d.GPUType, &d.RAMGB, &d.RAMType, &d.DiskType, &d.DiskGB, &d.HasCamera,
			&d.LocalIP, &d.PublicIP, &d.MAC)
		return d, err
	})
	if err != nil {
		return err
	}

	// DB'dagi status ~10s kechikishi mumkin — sahifadagi kompyuterlar uchun Redis'dan jonli qiymat
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = store.UUIDString(it.ID)
	}
	for i, live := range s.Presence.Live(ctx, ids) {
		if live != "" {
			items[i].Status = live
		}
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

// GET /api/devices/facets — har bir filtr bo'limi uchun qiymatlar va kompyuterlar soni
// (shu bo'limning o'z tanlovisiz, qolgan filtrlar bilan).
func (s *Server) deviceFacets(w http.ResponseWriter, r *http.Request, u auth.User) error {
	f, err := s.deviceFilter(r, u)
	if err != nil {
		return err
	}
	facets, err := analytics.Facets(r.Context(), s.Pool, f)
	if err != nil {
		return analyticsErr(err)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"facets": facets})
}

// devicePoint — xarita uchun: filtrga mos kompyuterlar maktab bo'yicha (kompyuter joylashuvi = maktab joylashuvi).
type devicePoint struct {
	SchoolID     int32   `json:"school_id"`
	Name         string  `json:"name"`
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
	Total        int64   `json:"total"`
	Online       int64   `json:"online"`
	NoConnection int64   `json:"no_connection"`
	Offline      int64   `json:"offline"`
}

const maxPoints = 30_000 // O'zbekistondagi maktablar sonidan ancha ko'p

// GET /api/devices/points — filtrga mos kompyuterlar xaritasi (maktab nuqtalari, holat bo'yicha sonlar).
// Joylashuvi kiritilmagan maktablardagi kompyuterlar alohida sanaladi (unlocated).
func (s *Server) devicePoints(w http.ResponseWriter, r *http.Request, u auth.User) error {
	f, err := s.deviceFilter(r, u)
	if err != nil {
		return err
	}
	where, args := f.DeviceSQL()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `SELECT sc.id, sc.name, sc.latitude, sc.longitude, count(*),
		count(*) FILTER (WHERE d.status = 'online'), count(*) FILTER (WHERE d.status = 'no_connection'),
		count(*) FILTER (WHERE d.status = 'offline')
		FROM devices d
		JOIN schools sc ON sc.id = d.school_id
		JOIN districts ds ON ds.id = d.district_id
		JOIN regions r ON r.id = d.region_id
		LEFT JOIN device_hw_profile hp ON hp.device_id = d.id
		WHERE `+where+`
		GROUP BY sc.id
		LIMIT `+strconv.Itoa(maxPoints+1), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []devicePoint{}
	var unlocated, located int64
	for rows.Next() {
		var p devicePoint
		var lat, lon *float64
		if err := rows.Scan(&p.SchoolID, &p.Name, &lat, &lon, &p.Total, &p.Online, &p.NoConnection, &p.Offline); err != nil {
			return err
		}
		if lat == nil || lon == nil {
			unlocated += p.Total
			continue
		}
		p.Lat, p.Lon = *lat, *lon
		located += p.Total
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	truncated := len(items) > maxPoints
	if truncated {
		items = items[:maxPoints]
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "located": located, "unlocated": unlocated, "truncated": truncated})
}
