package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

// Xavflar sahifasi: ogohlantirishlar ro'yxati (filtr, sahifalash) va xulosa (darajalar, turlar,
// eng ko'p xavfli maktablar, hududlar). Doira — foydalanuvchi huquqi yoki ?level=&id=.

// alertSeverity — xavf darajasi ogohlantirish turidan aniqlanadi (qoida bitta joyda, frontend
// tayyor `severity` ni oladi):
//
//	critical — agent fayli o'chirilgan yoki soxta (imzosi xato) buyruq: kimdir agentni ataylab buzmoqda;
//	high     — himoya buzilishi (helper/guardian/collector to'xtatilgan, sozlama buzilgan) va komponent olib tashlangan;
//	low      — yangi komponent qo'shilgan (ko'pincha ruxsat etilgan yangilash);
//	medium   — qolgani: komponent almashtirilgan, yangilanish o'rnatilmagan yoki qaytarilgan.
const alertSeverity = `CASE
	WHEN a.kind IN ('binary_missing', 'bad_command_signature') THEN 'critical'
	WHEN a.category = 'tamper' OR (a.category = 'hardware' AND a.kind = 'removed') THEN 'high'
	WHEN a.category = 'hardware' AND a.kind = 'added' THEN 'low'
	ELSE 'medium' END`

var (
	alertSeverities = []string{"critical", "high", "medium", "low"}
	alertCategories = []string{"hardware", "tamper", "update"}
	alertStatuses   = []string{"open", "resolved", "all"}
)

// alertFilter — ?status=open|resolved|all (standart open) ?category= ?severity= ?q= (kompyuter yoki maktab nomi).
type alertFilter struct {
	status     string
	categories []string
	severities []string
	search     string
}

func parseAlertFilter(r *http.Request) (alertFilter, error) {
	q := r.URL.Query()
	f := alertFilter{status: q.Get("status"), categories: q["category"], severities: q["severity"], search: strings.TrimSpace(q.Get("q"))}
	if f.status == "" {
		f.status = "open"
	}
	if !slices.Contains(alertStatuses, f.status) {
		return f, errInvalid("status: open | resolved | all")
	}
	for _, c := range f.categories {
		if !slices.Contains(alertCategories, c) {
			return f, errInvalid("category: hardware | tamper | update")
		}
	}
	for _, s := range f.severities {
		if !slices.Contains(alertSeverities, s) {
			return f, errInvalid("severity: critical | high | medium | low")
		}
	}
	return f, nil
}

// where — device_alerts (a) uchun shart. withSeverity=false — daraja chiplari sonini hisoblash uchun
// (har chip boshqa filtrlar bo'yicha nechta borligini ko'rsatadi).
func (f alertFilter) where(a *args, sc auth.Scope, withSeverity bool) string {
	w := []string{scopeSQL(a, sc, "a")}
	switch f.status {
	case "open":
		w = append(w, "a.resolved_at IS NULL")
	case "resolved":
		w = append(w, "a.resolved_at IS NOT NULL")
	}
	if len(f.categories) > 0 {
		w = append(w, "a.category = ANY("+a.add(f.categories)+"::text[])")
	}
	if withSeverity && len(f.severities) > 0 {
		w = append(w, "("+alertSeverity+") = ANY("+a.add(f.severities)+"::text[])")
	}
	if f.search != "" {
		p := a.add(likePattern(f.search))
		w = append(w, "(a.device_id IN (SELECT id FROM devices WHERE hostname ILIKE "+p+") OR a.school_id IN (SELECT id FROM schools WHERE name ILIKE "+p+"))")
	}
	return strings.Join(w, " AND ")
}

// ---------------------------------------------------------------- GET /api/alerts

type alertItem struct {
	ID           int64           `json:"id"`
	Category     string          `json:"category"`
	Kind         string          `json:"kind"`
	Severity     string          `json:"severity"`
	Details      json.RawMessage `json:"details"`
	OccurredAt   time.Time       `json:"occurred_at"`
	ResolvedAt   *time.Time      `json:"resolved_at"`
	ResolvedBy   *string         `json:"resolved_by"` // admin ismi (yoki logini)
	DeviceID     pgtype.UUID     `json:"device_id"`
	Hostname     string          `json:"hostname"`
	DeviceStatus string          `json:"device_status"`
	LastSeenAt   *time.Time      `json:"last_seen_at"`
	SchoolID     int32           `json:"school_id"`
	SchoolName   string          `json:"school_name"`
	DistrictName string          `json:"district_name"`
	RegionName   string          `json:"region_name"`
}

// alertCursor — keyingi sahifa uchun "<occurred_at RFC3339Nano>_<id>" (vaqt + id — teng vaqtlarda ham aniq tartib).
func alertCursor(t time.Time, id int64) string {
	return t.UTC().Format(time.RFC3339Nano) + "_" + strconv.FormatInt(id, 10)
}

func parseAlertCursor(s string) (time.Time, int64, bool) {
	ts, idStr, ok := strings.Cut(s, "_")
	if !ok {
		return time.Time{}, 0, false
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, 0, false
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	return t, id, err == nil
}

// listAlerts — ogohlantirishlar (yangisidan). ?limit=50 (≤ 200) ?cursor= (oldingi javobning next_cursor'i).
func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	f, err := parseAlertFilter(r)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 50, 1, 200)
	if err != nil {
		return err
	}
	var a args
	where := f.where(&a, sc, true)
	if c := r.URL.Query().Get("cursor"); c != "" {
		t, id, ok := parseAlertCursor(c)
		if !ok {
			return errInvalid("cursor noto'g'ri")
		}
		where += " AND (a.occurred_at, a.id) < (" + a.add(t) + ", " + a.add(id) + ")"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	// limit+1 ta o'qiladi: ortiqchasi bo'lsa — keyingi sahifa bor.
	rows, err := s.Pool.Query(ctx, `SELECT a.id, a.category, a.kind, `+alertSeverity+`, a.details, a.occurred_at, a.resolved_at,
			coalesce(nullif(usr.full_name, ''), usr.username), d.id, d.hostname, d.status::text, d.last_seen_at,
			s.id, s.name, ds.name, rg.name
		FROM device_alerts a
		JOIN devices d ON d.id = a.device_id
		JOIN schools s ON s.id = a.school_id
		JOIN districts ds ON ds.id = s.district_id
		JOIN regions rg ON rg.id = ds.region_id
		LEFT JOIN users usr ON usr.id = a.resolved_by
		WHERE `+where+`
		ORDER BY a.occurred_at DESC, a.id DESC
		LIMIT `+strconv.Itoa(limit+1), a...)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (alertItem, error) {
		var it alertItem
		err := row.Scan(&it.ID, &it.Category, &it.Kind, &it.Severity, &it.Details, &it.OccurredAt, &it.ResolvedAt,
			&it.ResolvedBy, &it.DeviceID, &it.Hostname, &it.DeviceStatus, &it.LastSeenAt,
			&it.SchoolID, &it.SchoolName, &it.DistrictName, &it.RegionName)
		return it, err
	})
	if err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		c := alertCursor(items[limit-1].OccurredAt, items[limit-1].ID)
		next = &c
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// ---------------------------------------------------------------- GET /api/alerts/summary

type alertStrip struct {
	Open        map[string]int64 `json:"open"`         // daraja -> hal qilinmaganlar (filtrsiz, doira bo'yicha)
	OpenDevices int64            `json:"open_devices"` // hal qilinmagan ogohlantirishi bor kompyuterlar
	New24h      int64            `json:"new_24h"`      // oxirgi 24 soatda kelganlar
	Resolved7d  int64            `json:"resolved_7d"`  // oxirgi 7 kunda hal qilinganlar
}

type alertKindStat struct {
	Category string `json:"category"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Alerts   int64  `json:"alerts"`
	Devices  int64  `json:"devices"`
}

type alertSchoolStat struct {
	ID       int32  `json:"id"`
	Name     string `json:"name"`
	District string `json:"district"`
	Alerts   int64  `json:"alerts"`
	Devices  int64  `json:"devices"`
}

type alertChildStat struct {
	ID     int32  `json:"id"`
	Name   string `json:"name"`
	Code   string `json:"code,omitempty"` // faqat viloyat (xarita uchun)
	Alerts int64  `json:"alerts"`
}

// alertSummary — xulosa: strip (filtrsiz), daraja chiplari (darajadan boshqa filtrlar bilan),
// turlar, eng ko'p xavfli 5 maktab va bola tugunlar (hammasi tanlangan filtrlar bilan).
func (s *Server) alertSummary(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	f, err := parseAlertFilter(r)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	strip := alertStrip{Open: map[string]int64{}}
	sevCounts := map[string]int64{}
	for _, sv := range alertSeverities {
		strip.Open[sv] = 0
		sevCounts[sv] = 0
	}
	kinds := []alertKindStat{}
	schools := []alertSchoolStat{}
	children := []alertChildStat{}
	child := sc.Level.Child()

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)

	g.Go(func() error { // strip — faqat doira
		var a args
		where := scopeSQL(&a, sc, "a")
		rows, err := s.Pool.Query(gctx, `SELECT `+alertSeverity+` AS sev,
				count(*) FILTER (WHERE a.resolved_at IS NULL),
				count(*) FILTER (WHERE a.occurred_at >= now() - interval '24 hours'),
				count(*) FILTER (WHERE a.resolved_at >= now() - interval '7 days')
			FROM device_alerts a
			WHERE `+where+` AND (a.resolved_at IS NULL OR a.occurred_at >= now() - interval '24 hours' OR a.resolved_at >= now() - interval '7 days')
			GROUP BY 1`, a...)
		if err != nil {
			return err
		}
		var sev string
		var open, fresh, resolved int64
		if _, err := pgx.ForEachRow(rows, []any{&sev, &open, &fresh, &resolved}, func() error {
			strip.Open[sev] = open
			strip.New24h += fresh
			strip.Resolved7d += resolved
			return nil
		}); err != nil {
			return err
		}
		var b args
		return s.Pool.QueryRow(gctx, `SELECT count(DISTINCT a.device_id) FROM device_alerts a
			WHERE `+scopeSQL(&b, sc, "a")+` AND a.resolved_at IS NULL`, b...).Scan(&strip.OpenDevices)
	})

	g.Go(func() error { // daraja chiplari
		var a args
		rows, err := s.Pool.Query(gctx, `SELECT `+alertSeverity+`, count(*) FROM device_alerts a
			WHERE `+f.where(&a, sc, false)+` GROUP BY 1`, a...)
		if err != nil {
			return err
		}
		var sev string
		var n int64
		_, err = pgx.ForEachRow(rows, []any{&sev, &n}, func() error { sevCounts[sev] = n; return nil })
		return err
	})

	g.Go(func() error { // turlar
		var a args
		rows, err := s.Pool.Query(gctx, `SELECT a.category, a.kind, `+alertSeverity+`, count(*), count(DISTINCT a.device_id)
			FROM device_alerts a WHERE `+f.where(&a, sc, true)+`
			GROUP BY a.category, a.kind ORDER BY 4 DESC, a.kind LIMIT 12`, a...)
		if err != nil {
			return err
		}
		kinds, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (alertKindStat, error) {
			var k alertKindStat
			err := row.Scan(&k.Category, &k.Kind, &k.Severity, &k.Alerts, &k.Devices)
			return k, err
		})
		return err
	})

	g.Go(func() error { // eng ko'p xavfli maktablar
		var a args
		rows, err := s.Pool.Query(gctx, `SELECT s.id, s.name, ds.name, t.n, t.devices
			FROM (SELECT a.school_id, count(*) AS n, count(DISTINCT a.device_id) AS devices
				FROM device_alerts a WHERE `+f.where(&a, sc, true)+`
				GROUP BY a.school_id ORDER BY 2 DESC, 1 LIMIT 5) t
			JOIN schools s ON s.id = t.school_id
			JOIN districts ds ON ds.id = s.district_id
			ORDER BY t.n DESC, s.name`, a...)
		if err != nil {
			return err
		}
		schools, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (alertSchoolStat, error) {
			var x alertSchoolStat
			err := row.Scan(&x.ID, &x.Name, &x.District, &x.Alerts, &x.Devices)
			return x, err
		})
		return err
	})

	if child != "" {
		g.Go(func() error { // bola tugunlar (viloyat / tuman / maktab)
			var key, join, code string
			switch child {
			case auth.LevelRegion:
				key, join, code = "region_id", "regions c ON c.id = t.k", "c.code"
			case auth.LevelDistrict:
				key, join, code = "district_id", "districts c ON c.id = t.k", "''"
			default:
				key, join, code = "school_id", "schools c ON c.id = t.k", "''"
			}
			var a args
			rows, err := s.Pool.Query(gctx, `SELECT c.id, c.name, `+code+`, t.n
				FROM (SELECT a.`+key+` AS k, count(*) AS n FROM device_alerts a WHERE `+f.where(&a, sc, true)+` GROUP BY 1) t
				JOIN `+join+`
				ORDER BY t.n DESC, c.name`, a...)
			if err != nil {
				return err
			}
			children, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (alertChildStat, error) {
				var x alertChildStat
				var id int64
				err := row.Scan(&id, &x.Name, &x.Code, &x.Alerts)
				x.ID = int32(id)
				return x, err
			})
			return err
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"strip":           strip,
		"severity_counts": sevCounts,
		"by_kind":         kinds,
		"top_schools":     schools,
		"child_level":     nilIfEmpty(string(child)),
		"by_child":        children,
	})
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
