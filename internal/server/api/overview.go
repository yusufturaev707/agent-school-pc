package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/rollout"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Umumiy panel uchun qo'shimcha ma'lumotlar: qamrov, agent salomatligi, e'tibor talab qiladigan
// maktablar va hodisalar lentasi. Hammasi foydalanuvchi doirasi (yoki ?level=&id=) bilan cheklanadi.

// args — parametrlangan dinamik SQL uchun ($1, $2 ...).
type args []any

func (a *args) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// scopeSQL — `alias` jadvalidagi region_id / district_id / school_id ustunlari bo'yicha doira sharti.
func scopeSQL(a *args, sc auth.Scope, alias string) string {
	region, district, school := sc.Filter()
	var w []string
	if region != nil {
		w = append(w, alias+".region_id = "+a.add(*region))
	}
	if district != nil {
		w = append(w, alias+".district_id = "+a.add(*district))
	}
	if school != nil {
		w = append(w, alias+".school_id = "+a.add(*school))
	}
	if len(w) == 0 {
		return "TRUE"
	}
	return strings.Join(w, " AND ")
}

// ---------------------------------------------------------------- GET /api/stats/overview

type coverage struct {
	Regions          int64 `json:"regions"`
	RegionsCovered   int64 `json:"regions_covered"`
	Districts        int64 `json:"districts"`
	DistrictsCovered int64 `json:"districts_covered"`
	Schools          int64 `json:"schools"`
	SchoolsCovered   int64 `json:"schools_covered"` // kamida bitta kompyuteri bor maktablar
}

type agentHealth struct {
	Latest   string                     `json:"latest"` // tarqatilayotgan (rollout > 0) eng yangi versiya; "" — reliz yo'q
	OnLatest int64                      `json:"on_latest"`
	Total    int64                      `json:"total"`
	Versions []db.AgentVersionCountsRow `json:"versions"`
}

// statsOverview — panel sarlavhasi va "Tizim salomatligi" bloki uchun.
func (s *Server) statsOverview(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	region, district, school := sc.Filter()

	var c coverage
	err = s.Pool.QueryRow(ctx, `
		WITH dv AS (
			SELECT DISTINCT school_id, district_id, region_id FROM devices
			WHERE uninstalled_at IS NULL
			  AND ($1::smallint IS NULL OR region_id = $1) AND ($2::int IS NULL OR district_id = $2) AND ($3::int IS NULL OR school_id = $3)
		)
		SELECT
			(SELECT count(*) FROM regions r WHERE ($1::smallint IS NULL OR r.id = $1)
				AND ($2::int IS NULL OR r.id = (SELECT region_id FROM districts WHERE id = $2))
				AND ($3::int IS NULL OR r.id = (SELECT ds.region_id FROM schools s JOIN districts ds ON ds.id = s.district_id WHERE s.id = $3))),
			(SELECT count(DISTINCT region_id) FROM dv),
			(SELECT count(*) FROM districts ds WHERE ($1::smallint IS NULL OR ds.region_id = $1) AND ($2::int IS NULL OR ds.id = $2)
				AND ($3::int IS NULL OR ds.id = (SELECT district_id FROM schools WHERE id = $3))),
			(SELECT count(DISTINCT district_id) FROM dv),
			(SELECT count(*) FROM schools s JOIN districts ds ON ds.id = s.district_id
				WHERE ($1::smallint IS NULL OR ds.region_id = $1) AND ($2::int IS NULL OR s.district_id = $2) AND ($3::int IS NULL OR s.id = $3)),
			(SELECT count(*) FROM dv)`,
		region, district, school).Scan(&c.Regions, &c.RegionsCovered, &c.Districts, &c.DistrictsCovered, &c.Schools, &c.SchoolsCovered)
	if err != nil {
		return err
	}

	ag, err := s.agentHealth(ctx, sc)
	if err != nil {
		return err
	}

	return writeJSON(w, http.StatusOK, map[string]any{
		"generated_at":      time.Now().UTC(),
		"alive_ttl_seconds": int(s.AliveTTL.Seconds()), // shuncha vaqt signal bo'lmasa — "aloqa yo'q"
		"coverage":          c,
		"agents":            ag,
	})
}

// agentHealth — doiradagi agent versiyalari va tarqatilayotgan eng yangi relizdagilar soni.
func (s *Server) agentHealth(ctx context.Context, sc auth.Scope) (agentHealth, error) {
	region, district, school := sc.Filter()
	versions, err := s.q().AgentVersionCounts(ctx, db.AgentVersionCountsParams{RegionID: region, DistrictID: district, SchoolID: school})
	if err != nil {
		return agentHealth{}, err
	}
	ag := agentHealth{Versions: versions}
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT version FROM agent_releases WHERE rollout_percent > 0`)
	if err != nil {
		return agentHealth{}, err
	}
	released, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return agentHealth{}, err
	}
	for _, v := range released {
		if ag.Latest == "" || rollout.CompareVersions(v, ag.Latest) > 0 {
			ag.Latest = v
		}
	}
	for _, v := range versions {
		ag.Total += v.Devices
		if ag.Latest != "" && v.Version != "?" && rollout.CompareVersions(v.Version, ag.Latest) >= 0 {
			ag.OnLatest += v.Devices
		}
	}
	return ag, nil
}

// ---------------------------------------------------------------- GET /api/stats/schools

type schoolRow struct {
	ID           int32      `json:"id"`
	Name         string     `json:"name"`
	DistrictName string     `json:"district_name"`
	RegionName   string     `json:"region_name"`
	Total        int64      `json:"total"`
	Online       int64      `json:"online"`
	NoConnection int64      `json:"no_connection"`
	Offline      int64      `json:"offline"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
}

// Maktab tanlovi: problem — kamida bitta kompyuter "yoniq, aloqa yo'q"; offline — birorta ham onlayn yo'q.
var schoolFilters = map[string]string{
	"all":     "TRUE",
	"problem": "no_connection > 0",
	"offline": "online = 0",
}

// statsSchools — maktablar holati: eng muammolisi birinchi (aloqasiz kompyuterlar ulushi, keyin onlayn ulushi).
func (s *Server) statsSchools(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	filter := r.URL.Query().Get("filter")
	if filter == "" {
		filter = "all"
	}
	cond, ok := schoolFilters[filter]
	if !ok {
		return errInvalid("filter: all | problem | offline")
	}
	limit, err := intParam(r, "limit", 20, 1, 500)
	if err != nil {
		return err
	}
	var a args
	where := scopeSQL(&a, sc, "d")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	// Chiplar uchun sonlar (hamma / muammoli / oflayn) — bitta o'tishda; ro'yxat — tanlangan filtr bo'yicha
	rows, err := s.Pool.Query(ctx, `WITH per AS (
			SELECT d.school_id, count(*) AS total,
				count(*) FILTER (WHERE d.status = 'online') AS online,
				count(*) FILTER (WHERE d.status = 'no_connection') AS no_connection,
				count(*) FILTER (WHERE d.status = 'offline') AS offline,
				max(d.last_seen_at) AS last_seen_at
			FROM devices d WHERE d.uninstalled_at IS NULL AND `+where+`
			GROUP BY d.school_id
		), counted AS (
			SELECT per.*, count(*) OVER () AS n_all,
				count(*) FILTER (WHERE no_connection > 0) OVER () AS n_problem,
				count(*) FILTER (WHERE online = 0) OVER () AS n_offline
			FROM per
		)
		SELECT p.school_id, s.name, ds.name, r.name, p.total, p.online, p.no_connection, p.offline, p.last_seen_at,
			p.n_all, p.n_problem, p.n_offline, (`+cond+`) AS matched
		FROM counted p
		JOIN schools s ON s.id = p.school_id
		JOIN districts ds ON ds.id = s.district_id
		JOIN regions r ON r.id = ds.region_id
		ORDER BY matched DESC, p.no_connection::float8 / p.total DESC, p.online::float8 / p.total, p.total DESC, s.name
		LIMIT `+strconv.Itoa(limit), a...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []schoolRow{}
	var nAll, nProblem, nOffline int64
	for rows.Next() {
		var it schoolRow
		var matched bool
		if err := rows.Scan(&it.ID, &it.Name, &it.DistrictName, &it.RegionName, &it.Total, &it.Online, &it.NoConnection,
			&it.Offline, &it.LastSeenAt, &nAll, &nProblem, &nOffline, &matched); err != nil {
			return err
		}
		if matched {
			items = append(items, it)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"counts": map[string]int64{"all": nAll, "problem": nProblem, "offline": nOffline},
	})
}
