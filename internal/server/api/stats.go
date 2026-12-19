package api

import (
	"math"
	"net/http"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Ierarxik statistika: Respublika -> Viloyat -> Tuman -> Maktab.
// Har endpoint `?level=...&id=...&from=...&to=...` qabul qiladi; level/id berilmasa — foydalanuvchi doirasi.

const statsMaxDays = 400

// metrics — bitta tugun ko'rsatkichlari.
//
//	total/online/offline/no_connection/broken — HOZIRGI holat
//	active          — davrda kamida bir marta yoqilgan kompyuterlar
//	uptime_seconds  — davrdagi jami yoniq vaqt
//	device_days     — "kompyuter x kun" juftliklari (o'rtacha = uptime_seconds / device_days)
//	alerts          — davrdagi hardware/tamper ogohlantirishlari
type metrics struct {
	Total         int64 `json:"total"`
	Online        int64 `json:"online"`
	Offline       int64 `json:"offline"`
	NoConnection  int64 `json:"no_connection"`
	Broken        int64 `json:"broken"`
	Active        int64 `json:"active"`
	UptimeSeconds int64 `json:"uptime_seconds"`
	DeviceDays    int64 `json:"device_days"`
	Alerts        int64 `json:"alerts"`

	// hisoblangan qiymatlar
	Percent                map[string]float64 `json:"percent"`
	Inactive               int64              `json:"inactive"`
	AvgUptimeSecondsPerDay int64              `json:"avg_uptime_seconds_per_day"`
}

func (m *metrics) add(r db.StatsSummaryRow) {
	m.Total += r.Total
	m.Online += r.Online
	m.Offline += r.Offline
	m.NoConnection += r.NoConnection
	m.Broken += r.Broken
	m.Active += r.Active
	m.UptimeSeconds += r.UptimeSeconds
	m.DeviceDays += r.DeviceDays
	m.Alerts += r.Alerts
}

// derive — foizlar va o'rtacha qiymatlarni hisoblaydi.
func (m *metrics) derive() {
	total := float64(max(m.Total, 1))
	pct := func(v int64) float64 { return math.Round(float64(v)*1000/total) / 10 }
	m.Percent = map[string]float64{
		"online": pct(m.Online), "offline": pct(m.Offline), "no_connection": pct(m.NoConnection),
		"broken": pct(m.Broken), "active": pct(m.Active),
	}
	m.Inactive = m.Total - m.Active
	if m.DeviceDays > 0 {
		m.AvgUptimeSecondsPerDay = m.UptimeSeconds / m.DeviceDays
	}
}

type childMetrics struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	metrics
}

// statsSummary — kompyuterlar holati + davr ko'rsatkichlari: umumiy va har bir bola tugun bo'yicha.
func (s *Server) statsSummary(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	start, end, err := parseRange(r, statsMaxDays)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	child := sc.Level.Child()
	rows, err := s.q().StatsSummary(r.Context(), db.StatsSummaryParams{
		ChildLevel: string(child), RegionID: region, DistrictID: district, SchoolID: school,
		RangeStart: start, RangeEnd: end,
	})
	if err != nil {
		return err
	}

	var totals metrics
	byChild := make(map[int32]db.StatsSummaryRow, len(rows))
	for _, row := range rows {
		totals.add(row)
		byChild[row.ChildID] = row
	}
	totals.derive()

	var id *int32
	if sc.Level != auth.LevelRepublic {
		id = ptr32(sc.ID)
	}
	result := map[string]any{"level": sc.Level, "id": id, "totals": totals, "children": []childMetrics{}}
	if child != "" {
		// Kompyuteri yo'q bolalar ham ro'yxatda ko'rinsin (nollar bilan)
		names, err := s.children(r, sc)
		if err != nil {
			return err
		}
		children := make([]childMetrics, 0, len(names))
		for _, n := range names {
			c := childMetrics{ID: n.ID, Name: n.Name}
			if row, ok := byChild[n.ID]; ok {
				c.add(row)
			}
			c.derive()
			children = append(children, c)
		}
		result["child_level"] = child
		result["children"] = children
	}
	return writeJSON(w, http.StatusOK, result)
}

// topApps — eng ko'p ishlatilgan dasturlar reytingi.
func (s *Server) topApps(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	start, end, err := parseRange(r, statsMaxDays)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 20, 1, 100)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	rows, err := s.q().TopApps(r.Context(), db.TopAppsParams{
		RegionID: region, DistrictID: district, SchoolID: school, RangeStart: start, RangeEnd: end, MaxRows: int32(limit),
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

// alertsReport — hardware o'zgarishi / tamper / update ogohlantirishlari hisoboti.
func (s *Server) alertsReport(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	start, end, err := parseRange(r, statsMaxDays)
	if err != nil {
		return err
	}
	onlyOpen := boolParam(r, "only_open")
	region, district, school := sc.Filter()
	ctx, q := r.Context(), s.q()
	byKind, err := q.AlertsByKind(ctx, db.AlertsByKindParams{
		RegionID: region, DistrictID: district, SchoolID: school, RangeStart: start, RangeEnd: end, OnlyOpen: onlyOpen,
	})
	if err != nil {
		return err
	}
	latest, err := q.LatestAlerts(ctx, db.LatestAlertsParams{
		RegionID: region, DistrictID: district, SchoolID: school, RangeStart: start, RangeEnd: end, OnlyOpen: onlyOpen,
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"by_kind": byKind, "latest": latest})
}

// agentVersions — agent versiyalari taqsimoti, update natijalari va rollback tarixi.
func (s *Server) agentVersions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	start, end, err := parseRange(r, statsMaxDays)
	if err != nil {
		return err
	}
	region, district, school := sc.Filter()
	ctx, q := r.Context(), s.q()
	versions, err := q.AgentVersionCounts(ctx, db.AgentVersionCountsParams{RegionID: region, DistrictID: district, SchoolID: school})
	if err != nil {
		return err
	}
	results, err := q.UpdateResults(ctx, db.UpdateResultsParams{
		RegionID: region, DistrictID: district, SchoolID: school, RangeStart: start, RangeEnd: end,
	})
	if err != nil {
		return err
	}
	rollbacks, err := q.Rollbacks(ctx, db.RollbacksParams{
		RegionID: region, DistrictID: district, SchoolID: school, RangeStart: start, RangeEnd: end,
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"versions": versions, "update_results": results, "rollbacks": rollbacks})
}
