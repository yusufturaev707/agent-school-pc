package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

// Hodisalar lentasi (Umumiy panel, Boshqaruv markazi, Loglar): holat o'zgarishlari, ogohlantirishlar
// va agent xatolari bitta ro'yxatda. GET /api/events — yozuvlar, GET /api/events/stats — jami va
// vaqt gistogrammasi. Ikkalasi bir xil filtrlarni qabul qiladi (eventFilter).

type eventRow struct {
	Time         time.Time   `json:"time"`
	Type         string      `json:"type"`  // status | alert | log
	Level        string      `json:"level"` // info | warn | error
	Kind         string      `json:"kind"`  // status: online/offline/no_connection; alert: kind; log: daraja
	Category     string      `json:"category,omitempty"`
	Message      string      `json:"message,omitempty"` // status: sabab (reason); log: xabar matni
	AlertID      *int64      `json:"alert_id,omitempty"`
	DeviceID     pgtype.UUID `json:"device_id"`
	Hostname     string      `json:"hostname"`
	SchoolID     int32       `json:"school_id"`
	SchoolName   string      `json:"school_name"`
	DistrictName string      `json:"district_name"`
	RegionName   string      `json:"region_name"`
}

// Daraja qoidasi (hamma joyda bir xil): aloqa uzilishi va hardware/update ogohlantirishi — warn,
// himoya buzilishi va agent ERROR logi — error, qolgani — info.
const (
	statusLevel = `CASE e.status WHEN 'no_connection' THEN 'warn' ELSE 'info' END`
	alertLevel  = `CASE a.category WHEN 'tamper' THEN 'error' ELSE 'warn' END`
	logLevel    = `CASE WHEN upper(l.level) LIKE 'ERR%' THEN 'error' WHEN upper(l.level) LIKE 'WARN%' THEN 'warn' ELSE 'info' END`
)

var (
	eventTypes  = []string{"status", "alert", "log"}
	eventLevels = []string{"info", "warn", "error"}
)

// eventSource — hodisa manbai: jadval va uning qisqa nomi (devices d bilan birga), vaqt ustuni va daraja ifodasi.
type eventSource struct {
	typ, table, alias, timeCol, level string
}

func (src eventSource) from() string {
	return src.table + " " + src.alias + " JOIN devices d ON d.id = " + src.alias + ".device_id"
}

var eventSources = []eventSource{
	{"status", "status_events", "e", "e.time", statusLevel},
	{"alert", "device_alerts", "a", "a.occurred_at", alertLevel},
	{"log", "agent_logs", "l", "l.time", logLevel},
}

// eventFilter — ?since=&until= (ISO 8601; standart — oxirgi 24 soat) ?type= ?severity= ?q= va doira (level/id).
type eventFilter struct {
	since, until time.Time
	types        []string
	levels       []string
	search       string // kompyuter nomi yoki maktab nomi bo'yicha
}

// eventMaxSpan — bitta so'rovdagi eng uzun davr (hypertable bo'laklari ko'p o'qilmasin).
const eventMaxSpan = 31 * 24 * time.Hour

func parseEventFilter(r *http.Request) (eventFilter, error) {
	q := r.URL.Query()
	f := eventFilter{until: time.Now(), types: q["type"], levels: q["severity"], search: strings.TrimSpace(q.Get("q"))}
	if v := q.Get("until"); v != "" {
		t, ok := parseTime(v)
		if !ok {
			return f, errInvalid("until: ISO 8601")
		}
		f.until = t
	}
	f.since = f.until.Add(-24 * time.Hour)
	if v := q.Get("since"); v != "" {
		t, ok := parseTime(v)
		if !ok {
			return f, errInvalid("since: ISO 8601")
		}
		f.since = t
	}
	if !f.since.Before(f.until) || f.until.Sub(f.since) > eventMaxSpan {
		return f, errInvalid("since..until oralig'i 0 dan katta va ko'pi bilan 31 kun bo'lishi kerak")
	}
	if len(f.types) == 0 {
		f.types = eventTypes
	}
	for _, t := range f.types {
		if !slices.Contains(eventTypes, t) {
			return f, errInvalid("type: status | alert | log")
		}
	}
	for _, l := range f.levels {
		if !slices.Contains(eventLevels, l) {
			return f, errInvalid("severity: info | warn | error")
		}
	}
	return f, nil
}

// likePattern — foydalanuvchi matnini ILIKE uchun xavfsiz qiladi (% va _ oddiy belgi bo'lib qoladi).
func likePattern(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}

// selects — har tanlangan manba uchun "SELECT <cols(src)> FROM ... WHERE ..." (vaqt, doira, qidiruv, daraja).
// cols manba ustunlarini qaytaradi; extra — WHERE oxiriga qo'shiladigan qism (ORDER/LIMIT).
func (f eventFilter) selects(a *args, sc auth.Scope, cols func(src eventSource) string, extra string) []string {
	pSince, pUntil := a.add(f.since), a.add(f.until)
	common := scopeSQL(a, sc, "d")
	if f.search != "" {
		p := a.add(likePattern(f.search))
		common += " AND (d.hostname ILIKE " + p + " OR d.school_id IN (SELECT id FROM schools WHERE name ILIKE " + p + "))"
	}
	var pLevels string
	if len(f.levels) > 0 {
		pLevels = a.add(f.levels)
	}
	var parts []string
	for _, src := range eventSources {
		if !slices.Contains(f.types, src.typ) {
			continue
		}
		where := src.timeCol + " >= " + pSince + " AND " + src.timeCol + " < " + pUntil + " AND " + common
		if pLevels != "" {
			where += " AND (" + src.level + ") = ANY(" + pLevels + "::text[])"
		}
		parts = append(parts, "(SELECT "+cols(src)+" FROM "+src.from()+" WHERE "+where+extra+")")
	}
	return parts
}

// ---------------------------------------------------------------- GET /api/events

// events — hodisalar (yangisidan). ?limit=50 (≤ 500). Keyingi sahifa: until = oxirgi yozuv vaqti.
func (s *Server) events(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	f, err := parseEventFilter(r)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 50, 1, 500)
	if err != nil {
		return err
	}
	lim := strconv.Itoa(limit)

	var a args
	// Har manbadan ko'pi bilan limit ta (vaqt indeksi bo'yicha), keyin umumiy tartib.
	parts := f.selects(&a, sc, func(src eventSource) string {
		// Har manbada ustun nomlari bir xil: bitta manba tanlanganda ham tashqi so'rov u.type, u.level ... ni topadi.
		var kind, category, message, alertID string
		switch src.typ {
		case "status":
			kind, category, message, alertID = "e.status::text", "''", "e.reason", "NULL::bigint"
		case "alert":
			kind, category, message, alertID = "a.kind", "a.category", "''", "a.id"
		default:
			kind, category, message, alertID = "l.level", "''", "left(l.message, 500)", "NULL::bigint"
		}
		return src.timeCol + " AS time, '" + src.typ + "' AS type, " + src.level + " AS level, " + kind + " AS kind, " +
			category + " AS category, " + message + " AS message, " + alertID + " AS alert_id, " + src.alias + ".device_id AS device_id"
	}, " ORDER BY 1 DESC LIMIT "+lim)

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `SELECT u.time, u.type, u.level, u.kind, u.category, u.message, u.alert_id, u.device_id,
			d.hostname, s.id, s.name, ds.name, r.name
		FROM (`+strings.Join(parts, "\nUNION ALL\n")+`) u
		JOIN devices d ON d.id = u.device_id
		JOIN schools s ON s.id = d.school_id
		JOIN districts ds ON ds.id = s.district_id
		JOIN regions r ON r.id = ds.region_id
		ORDER BY u.time DESC
		LIMIT `+lim, a...)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (eventRow, error) {
		var e eventRow
		err := row.Scan(&e.Time, &e.Type, &e.Level, &e.Kind, &e.Category, &e.Message, &e.AlertID, &e.DeviceID,
			&e.Hostname, &e.SchoolID, &e.SchoolName, &e.DistrictName, &e.RegionName)
		return e, err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "since": f.since.UTC(), "until": f.until.UTC()})
}

// ---------------------------------------------------------------- GET /api/events/stats

type eventBucket struct {
	Time  time.Time `json:"time"`
	Info  int64     `json:"info"`
	Warn  int64     `json:"warn"`
	Error int64     `json:"error"`
}

func (b *eventBucket) add(level string, n int64) {
	switch level {
	case "error":
		b.Error += n
	case "warn":
		b.Warn += n
	default:
		b.Info += n
	}
}

// histStep — gistogramma qadami: davrga qarab 12–48 ta ustun chiqadi.
func histStep(span time.Duration) time.Duration {
	switch {
	case span <= 20*time.Minute:
		return time.Minute
	case span <= 2*time.Hour:
		return 5 * time.Minute
	case span <= 48*time.Hour:
		return time.Hour
	}
	return 24 * time.Hour
}

// bucketStart — t ni qadam boshiga tushiradi (Toshkent vaqti bo'yicha; O'zbekistonda yozgi vaqt yo'q,
// shuning uchun kun = 24 soat va kunlik ustun Toshkent yarim tunidan boshlanadi).
func bucketStart(t time.Time, step time.Duration) time.Time {
	t = t.In(Tashkent)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Tashkent)
	return day.Add(t.Sub(day) / step * step)
}

// eventStats — tanlangan filtrlar bo'yicha darajalar jami, vaqt gistogrammasi (bo'sh ustunlar ham)
// va oxirgi daqiqadagi hodisalar soni (jonli ko'rsatkich, davrdan qat'i nazar).
func (s *Server) eventStats(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	f, err := parseEventFilter(r)
	if err != nil {
		return err
	}
	step := histStep(f.until.Sub(f.since))
	origin := bucketStart(f.since, step)

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var a args
	pStep, pOrigin := a.add(int64(step/time.Second)), a.add(origin)
	parts := f.selects(&a, sc, func(src eventSource) string {
		return src.timeCol + " AS t, " + src.level + " AS level"
	}, "")
	rows, err := s.Pool.Query(ctx, `SELECT date_bin(`+pStep+`::int * interval '1 second', u.t, `+pOrigin+`) AS b, u.level, count(*)
		FROM (`+strings.Join(parts, "\nUNION ALL\n")+`) u
		GROUP BY 1, 2`, a...)
	if err != nil {
		return err
	}
	counts := map[time.Time]*eventBucket{}
	var b time.Time
	var level string
	var n int64
	_, err = pgx.ForEachRow(rows, []any{&b, &level, &n}, func() error {
		k := b.UTC()
		if counts[k] == nil {
			counts[k] = &eventBucket{}
		}
		counts[k].add(level, n)
		return nil
	})
	if err != nil {
		return err
	}

	// Oxirgi daqiqa — o'sha filtrlar, faqat vaqt oralig'i boshqa.
	recent := f
	recent.until = time.Now()
	recent.since = recent.until.Add(-time.Minute)
	var ra args
	rparts := recent.selects(&ra, sc, func(src eventSource) string { return "1" }, "")
	var lastMinute int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM (`+strings.Join(rparts, "\nUNION ALL\n")+`) u`, ra...).Scan(&lastMinute); err != nil {
		return err
	}

	buckets := []eventBucket{}
	var total eventBucket
	for t := origin; t.Before(f.until); t = t.Add(step) {
		row := eventBucket{Time: t.UTC()}
		if c := counts[t.UTC()]; c != nil {
			row.Info, row.Warn, row.Error = c.Info, c.Warn, c.Error
		}
		total.Info, total.Warn, total.Error = total.Info+row.Info, total.Warn+row.Warn, total.Error+row.Error
		buckets = append(buckets, row)
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"since":        f.since.UTC(),
		"until":        f.until.UTC(),
		"step_seconds": int64(step / time.Second),
		"totals": map[string]int64{
			"info": total.Info, "warn": total.Warn, "error": total.Error, "total": total.Info + total.Warn + total.Error,
		},
		"last_minute": lastMinute,
		"buckets":     buckets,
	})
}
