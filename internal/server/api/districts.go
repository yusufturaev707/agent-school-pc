package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

// districtStat — bitta tuman: maktablar, kompyuterlarning hozirgi holati va ochiq xavflar.
type districtStat struct {
	ID           int32  `json:"id"`
	Name         string `json:"name"`
	RegionID     int16  `json:"region_id"`
	RegionName   string `json:"region_name"`
	RegionCode   string `json:"region_code"`
	Schools      int64  `json:"schools"`
	Located      int64  `json:"located"`         // koordinatasi kiritilgan maktablar
	Covered      int64  `json:"schools_covered"` // kamida bitta kompyuteri bor maktablar
	Devices      int64  `json:"devices"`
	Online       int64  `json:"online"`
	NoConnection int64  `json:"no_connection"`
	Offline      int64  `json:"offline"`
	Broken       int64  `json:"broken"`
	OpenAlerts   int64  `json:"open_alerts"`
	AlertDevices int64  `json:"alert_devices"` // ochiq xavfi bor kompyuterlar
}

// GET /api/stats/districts[?level=..&id=..] — doiradagi barcha tumanlar bitta javobda (~200 qator).
// "Tumanlar" sahifasidagi jadval, xarita yon kartasi va maktablar sahifasidagi tuman tanlovi uchun.
// Kompyuteri yo'q tumanlar ham qaytadi (nollar bilan) — ular ham ro'yxatda ko'rinishi kerak.
func (s *Server) statsDistricts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	// $1..$3 — doira. Maktab darajasidagi foydalanuvchi faqat o'z tumanini (va o'z maktabi sonlarini) ko'radi.
	rows, err := s.Pool.Query(ctx, `
		WITH dev AS (
			SELECT district_id, count(*) AS total,
			       count(*) FILTER (WHERE status = 'online') AS online,
			       count(*) FILTER (WHERE status = 'no_connection') AS no_connection,
			       count(*) FILTER (WHERE status = 'offline') AS offline,
			       count(*) FILTER (WHERE condition = 'broken') AS broken,
			       count(DISTINCT school_id) AS covered
			FROM devices
			WHERE uninstalled_at IS NULL
			  AND ($1::int2 IS NULL OR region_id = $1)
			  AND ($2::int4 IS NULL OR district_id = $2)
			  AND ($3::int4 IS NULL OR school_id = $3)
			GROUP BY district_id
		), sch AS (
			SELECT district_id, count(*) AS schools, count(latitude) AS located
			FROM schools
			WHERE ($3::int4 IS NULL OR id = $3)
			GROUP BY district_id
		), al AS (
			SELECT district_id, count(*) AS alerts, count(DISTINCT device_id) AS devices
			FROM device_alerts
			WHERE resolved_at IS NULL
			  AND ($1::int2 IS NULL OR region_id = $1)
			  AND ($2::int4 IS NULL OR district_id = $2)
			  AND ($3::int4 IS NULL OR school_id = $3)
			GROUP BY district_id
		)
		SELECT ds.id, ds.name, ds.region_id, rg.name, rg.code,
		       coalesce(sch.schools, 0), coalesce(sch.located, 0), coalesce(dev.covered, 0),
		       coalesce(dev.total, 0), coalesce(dev.online, 0), coalesce(dev.no_connection, 0),
		       coalesce(dev.offline, 0), coalesce(dev.broken, 0),
		       coalesce(al.alerts, 0), coalesce(al.devices, 0)
		FROM districts ds
		JOIN regions rg ON rg.id = ds.region_id
		LEFT JOIN sch ON sch.district_id = ds.id
		LEFT JOIN dev ON dev.district_id = ds.id
		LEFT JOIN al ON al.district_id = ds.id
		WHERE ($1::int2 IS NULL OR ds.region_id = $1)
		  AND ($2::int4 IS NULL OR ds.id = $2)
		  AND ($3::int4 IS NULL OR ds.id = (SELECT district_id FROM schools WHERE id = $3))
		ORDER BY rg.name, ds.name`, region, district, school)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (districtStat, error) {
		var d districtStat
		err := row.Scan(&d.ID, &d.Name, &d.RegionID, &d.RegionName, &d.RegionCode,
			&d.Schools, &d.Located, &d.Covered, &d.Devices, &d.Online, &d.NoConnection,
			&d.Offline, &d.Broken, &d.OpenAlerts, &d.AlertDevices)
		return d, err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
