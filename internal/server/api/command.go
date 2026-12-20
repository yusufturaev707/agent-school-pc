package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

// Boshqaruv markazi (GET /api/stats/command): rahbar uchun bir qarashda —
// oddiy tildagi xulosalar, bola tugunlar (hudud / tuman / maktab) reytingi va tafsiloti,
// xavfsizlik indeksi va hal qilinmagan ogohlantirishlar. Hammasi foydalanuvchi doirasida.
// Xulosalar matni qat'iy qoidalar asosida haqiqiy sonlardan yasaladi — to'qilgan raqam yo'q.

// cmdNode — bitta bola tugun (yoki butun doira) ko'rsatkichlari.
type cmdNode struct {
	ID             int32  `json:"id"`
	Name           string `json:"name"`
	Schools        int64  `json:"schools"`         // ro'yxatdagi maktablar
	SchoolsCovered int64  `json:"schools_covered"` // kamida bitta kompyuteri borlari
	Total          int64  `json:"total"`
	Online         int64  `json:"online"`
	NoConnection   int64  `json:"no_connection"`
	Offline        int64  `json:"offline"`
	OpenAlerts     int64  `json:"open_alerts"`
	Alerts7d       int64  `json:"alerts_7d"`      // oxirgi 7 kunda kelgan ogohlantirishlar
	AlertsPrev7d   int64  `json:"alerts_prev_7d"` // undan oldingi 7 kunda
	ActiveToday    int64  `json:"active_today"`   // bugun kamida bir marta yoqilgan
	// Kecha shu vaqtgacha yoqilganlar — "bugun"ni yarim kun bilan butun kunga solishtirmaslik uchun
	ActiveYesterday int64 `json:"active_yesterday"`
}

func (n cmdNode) onlinePct() float64 {
	if n.Total == 0 {
		return 0
	}
	return float64(n.Online) / float64(n.Total) * 100
}

func (n *cmdNode) add(o cmdNode) {
	n.Schools += o.Schools
	n.SchoolsCovered += o.SchoolsCovered
	n.Total += o.Total
	n.Online += o.Online
	n.NoConnection += o.NoConnection
	n.Offline += o.Offline
	n.OpenAlerts += o.OpenAlerts
	n.Alerts7d += o.Alerts7d
	n.AlertsPrev7d += o.AlertsPrev7d
	n.ActiveToday += o.ActiveToday
	n.ActiveYesterday += o.ActiveYesterday
}

// secCheck — xavfsizlik tekshiruvi: nechta kompyuter talabga mos (ok) / jami.
type secCheck struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	OK    int64  `json:"ok"`
	Total int64  `json:"total"`
}

type insight struct {
	Tone  string `json:"tone"` // success | warning | error
	Icon  string `json:"icon"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Link  string `json:"link,omitempty"` // admin paneldagi sahifa (masalan, /alerts)
}

type alertKindCount struct {
	Category string `json:"category"`
	Kind     string `json:"kind"`
	Alerts   int64  `json:"alerts"`
	Devices  int64  `json:"devices"`
}

// keyCols — bola daraja bo'yicha guruhlash ustuni: devices / device_alerts jadvali va schools (s) + districts (ds) uchun.
func keyCols(child auth.Level) (dev, school string) {
	switch child {
	case auth.LevelRegion:
		return "region_id", "ds.region_id"
	case auth.LevelDistrict:
		return "district_id", "s.district_id"
	case auth.LevelSchool:
		return "school_id", "s.id"
	}
	return "0", "0" // maktab darajasi: bola yo'q — hammasi bitta guruh
}

// unsupportedOS — Microsoft yordami tugagan Windows versiyalari (xavfsizlik yangilanishi kelmaydi).
const unsupportedOS = `d.os = 'windows' AND coalesce(d.os_version, '') ~ '^Windows (XP|Vista|7|8)( |\.|$)'`

func (s *Server) statsCommand(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	child := sc.Level.Child()
	devKey, schoolKey := keyCols(child)
	col := func(alias string) string { // guruhlash ifodasi: "d.region_id" yoki "0"
		if devKey == "0" {
			return "0"
		}
		return alias + "." + devKey
	}
	now := time.Now()
	y, m, d := now.In(Tashkent).Date()
	todayStart := time.Date(y, m, d, 0, 0, 0, 0, Tashkent)

	// Har bir so'rov bola tugun bo'yicha o'z maydonlarini to'ldiradi (birinchi ustun — tugun ID);
	// natijalar keyin cmdNode.add bilan qo'shiladi.
	type part struct {
		sql  string
		args args
		scan func(row pgx.Rows, n *cmdNode) error
	}
	var parts []part
	{ // 1) kompyuterlar holati
		var a args
		where := scopeSQL(&a, sc, "d")
		parts = append(parts, part{`SELECT ` + col("d") + `::int, count(*),
				count(*) FILTER (WHERE d.status = 'online'),
				count(*) FILTER (WHERE d.status = 'no_connection'),
				count(*) FILTER (WHERE d.status = 'offline'),
				count(DISTINCT d.school_id)
			FROM devices d WHERE d.uninstalled_at IS NULL AND ` + where + ` GROUP BY 1`, a,
			func(row pgx.Rows, n *cmdNode) error {
				return row.Scan(&n.ID, &n.Total, &n.Online, &n.NoConnection, &n.Offline, &n.SchoolsCovered)
			}})
	}
	{ // 2) ro'yxatdagi maktablar
		var a args
		region, district, school := sc.Filter()
		w := []string{"TRUE"}
		if region != nil {
			w = append(w, "ds.region_id = "+a.add(*region))
		}
		if district != nil {
			w = append(w, "s.district_id = "+a.add(*district))
		}
		if school != nil {
			w = append(w, "s.id = "+a.add(*school))
		}
		parts = append(parts, part{`SELECT ` + schoolKey + `::int, count(*)
			FROM schools s JOIN districts ds ON ds.id = s.district_id WHERE ` + strings.Join(w, " AND ") + ` GROUP BY 1`, a,
			func(row pgx.Rows, n *cmdNode) error { return row.Scan(&n.ID, &n.Schools) }})
	}
	{ // 3) ogohlantirishlar: hal qilinmaganlar va oxirgi ikki hafta
		var a args
		where := scopeSQL(&a, sc, "a")
		parts = append(parts, part{`SELECT ` + col("a") + `::int,
				count(*) FILTER (WHERE a.resolved_at IS NULL),
				count(*) FILTER (WHERE a.occurred_at >= now() - interval '7 days'),
				count(*) FILTER (WHERE a.occurred_at >= now() - interval '14 days' AND a.occurred_at < now() - interval '7 days')
			FROM device_alerts a
			WHERE ` + where + ` AND (a.resolved_at IS NULL OR a.occurred_at >= now() - interval '14 days') GROUP BY 1`, a,
			func(row pgx.Rows, n *cmdNode) error {
				return row.Scan(&n.ID, &n.OpenAlerts, &n.Alerts7d, &n.AlertsPrev7d)
			}})
	}
	{ // 4) bugun va kecha (shu vaqtgacha) yoqilgan kompyuterlar
		var a args
		where := scopeSQL(&a, sc, "d")
		today := a.add(todayStart)
		ystart := a.add(todayStart.AddDate(0, 0, -1))
		cut := a.add(now.AddDate(0, 0, -1))
		parts = append(parts, part{`SELECT ` + col("d") + `::int,
				count(DISTINCT u.device_id) FILTER (WHERE u.time >= ` + today + `),
				count(DISTINCT u.device_id) FILTER (WHERE u.time < ` + cut + `)
			FROM uptime_samples u JOIN devices d ON d.id = u.device_id
			WHERE u.time >= ` + ystart + ` AND d.uninstalled_at IS NULL AND ` + where + ` GROUP BY 1`, a,
			func(row pgx.Rows, n *cmdNode) error { return row.Scan(&n.ID, &n.ActiveToday, &n.ActiveYesterday) }})
	}

	var sec struct{ total, osOK, tamperOK, hwOK, seenOK int64 }
	var kinds []alertKindCount
	var ag agentHealth

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	partials := make([][]cmdNode, len(parts))
	for i, p := range parts {
		g.Go(func() error {
			rows, err := s.Pool.Query(gctx, p.sql, p.args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var n cmdNode
				if err := p.scan(rows, &n); err != nil {
					return err
				}
				partials[i] = append(partials[i], n)
			}
			return rows.Err()
		})
	}
	g.Go(func() error { // xavfsizlik tekshiruvlari
		var a args
		where := scopeSQL(&a, sc, "d")
		return s.Pool.QueryRow(gctx, `SELECT count(*),
				count(*) FILTER (WHERE NOT (`+unsupportedOS+`)),
				count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM device_alerts a
					WHERE a.device_id = d.id AND a.category = 'tamper' AND a.resolved_at IS NULL)),
				count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM device_alerts a
					WHERE a.device_id = d.id AND a.category = 'hardware' AND a.resolved_at IS NULL)),
				count(*) FILTER (WHERE d.last_seen_at >= now() - interval '7 days')
			FROM devices d WHERE d.uninstalled_at IS NULL AND `+where, a...).
			Scan(&sec.total, &sec.osOK, &sec.tamperOK, &sec.hwOK, &sec.seenOK)
	})
	g.Go(func() error { // hal qilinmagan ogohlantirishlar turi bo'yicha
		var a args
		where := scopeSQL(&a, sc, "a")
		rows, err := s.Pool.Query(gctx, `SELECT a.category, a.kind, count(*), count(DISTINCT a.device_id)
			FROM device_alerts a WHERE a.resolved_at IS NULL AND `+where+`
			GROUP BY 1, 2 ORDER BY 3 DESC, 1, 2 LIMIT 10`, a...)
		if err != nil {
			return err
		}
		kinds, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (alertKindCount, error) {
			var k alertKindCount
			return k, row.Scan(&k.Category, &k.Kind, &k.Alerts, &k.Devices)
		})
		return err
	})
	g.Go(func() (err error) {
		ag, err = s.agentHealth(gctx, sc)
		return err
	})
	if err := g.Wait(); err != nil {
		return err
	}
	nodes := map[int32]*cmdNode{}
	for _, ps := range partials {
		for _, p := range ps {
			n, ok := nodes[p.ID]
			if !ok {
				n = &cmdNode{ID: p.ID}
				nodes[p.ID] = n
			}
			n.add(p)
		}
	}

	// Doira jami va bola tugunlar (kompyuteri yo'qlari ham ro'yxatda — nollar bilan)
	var totals cmdNode
	for _, n := range nodes {
		totals.add(*n)
	}
	children := []cmdNode{}
	if child != "" {
		names, err := s.children(r, sc)
		if err != nil {
			return err
		}
		for _, nm := range names {
			n := cmdNode{ID: nm.ID}
			if got, ok := nodes[nm.ID]; ok {
				n = *got
			}
			n.Name = nm.Name
			children = append(children, n)
		}
	}

	checks := []secCheck{
		{Key: "seen", Label: "Oxirgi 7 kunda aloqada bo'lgan", Hint: "Agent ishlayapti va serverga signal yuborgan", OK: sec.seenOK, Total: sec.total},
		{Key: "tamper", Label: "Himoya buzilmagan", Hint: "Agent fayli, xizmati yoki sozlamasi buzilgani haqida hal qilinmagan ogohlantirish yo'q", OK: sec.tamperOK, Total: sec.total},
		{Key: "hardware", Label: "Uskuna o'zgarishi tasdiqlangan", Hint: "Komponent olib qo'yilgani / almashtirilgani haqida hal qilinmagan ogohlantirish yo'q", OK: sec.hwOK, Total: sec.total},
		{Key: "os", Label: "Qo'llab-quvvatlanadigan OT", Hint: "Windows 7 / 8 / Vista / XP emas — xavfsizlik yangilanishlari keladi", OK: sec.osOK, Total: sec.total},
	}
	if ag.Latest != "" {
		checks = append(checks, secCheck{Key: "agent", Label: "Agent eng yangi versiyada", Hint: "Tarqatilayotgan eng yangi reliz: " + ag.Latest, OK: ag.OnLatest, Total: ag.Total})
	}

	return writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"level":        sc.Level,
		"child_level":  child,
		"totals":       totals,
		"children":     children,
		"insights":     buildInsights(sc.Level, child, totals, children, checks, ag),
		"security":     map[string]any{"score": securityScore(checks), "checks": checks},
		"open_alerts":  kinds,
		"agent_latest": ag.Latest,
	})
}

// securityScore — tekshiruvlar ulushlarining o'rtachasi (0–100). Kompyuter yo'q bo'lsa — nil.
func securityScore(checks []secCheck) *int {
	var sum float64
	var n int
	for _, c := range checks {
		if c.Total > 0 {
			sum += float64(c.OK) / float64(c.Total) * 100
			n++
		}
	}
	if n == 0 {
		return nil
	}
	v := int(math.Floor(sum / float64(n)))
	return &v
}

// minDevices — reytingda "eng faol / eng past" deyish uchun kamida shuncha kompyuter kerak
// (2 ta kompyuterli tumanni "eng faol" deb ko'rsatish chalg'itadi).
const minDevices = 5

var childNoun = map[auth.Level]string{auth.LevelRegion: "hudud", auth.LevelDistrict: "tuman", auth.LevelSchool: "maktab"}
var levelAvg = map[auth.Level]string{
	auth.LevelRepublic: "respublika o'rtachasi", auth.LevelRegion: "viloyat o'rtachasi",
	auth.LevelDistrict: "tuman o'rtachasi", auth.LevelSchool: "maktab bo'yicha",
}

// childLink — bola tugun sahifasi (maktab — uning kompyuterlari).
func childLink(child auth.Level, id int32) string {
	if child == auth.LevelSchool {
		return fmt.Sprintf("/devices?level=school&id=%d", id)
	}
	return fmt.Sprintf("/explore?level=%s&id=%d", child, id)
}

// buildInsights — oddiy tildagi xulosalar (ko'pi bilan 4 ta), muhimlik tartibida:
// eng faol bola, eng past bola, ogohlantirishlar o'sishi, himoya buzilishi, eskirgan OT, eski agent.
func buildInsights(level, child auth.Level, totals cmdNode, children []cmdNode, checks []secCheck, ag agentHealth) []insight {
	out := []insight{}
	if totals.Total == 0 {
		return out
	}
	avg := totals.onlinePct()
	avgText := fmt.Sprintf("%s — %s%%", levelAvg[level], fmtPct(avg))

	var cand []cmdNode
	for _, c := range children {
		if c.Total >= minDevices {
			cand = append(cand, c)
		}
	}
	if len(cand) >= 2 {
		sort.SliceStable(cand, func(i, j int) bool {
			if pi, pj := cand[i].onlinePct(), cand[j].onlinePct(); pi != pj {
				return pi > pj
			}
			return cand[i].Total > cand[j].Total
		})
		best, worst := cand[0], cand[len(cand)-1]
		text := fmt.Sprintf("Kompyuterlarning %s foizi onlayn (%s).", fmtPct(best.onlinePct()), avgText)
		if t := activityDelta(best); t != "" {
			text += " " + t
		}
		out = append(out, insight{Tone: "success", Icon: "trend", Title: best.Name + " — eng faol " + childNoun[child], Text: text, Link: childLink(child, best.ID)})

		if wp := worst.onlinePct(); wp < avg-5 || wp < 60 {
			text := fmt.Sprintf("Kompyuterlarning faqat %s foizi onlayn (%s). ", fmtPct(wp), avgText)
			if worst.NoConnection >= worst.Offline {
				text += fmt.Sprintf("Asosiy sabab: %s ta kompyuter yoniq, lekin serverga signal yubormayapti (internet yoki agent).", fmtInt(worst.NoConnection))
			} else {
				text += fmt.Sprintf("Asosiy sabab: %s ta kompyuter o'chiq.", fmtInt(worst.Offline))
			}
			out = append(out, insight{Tone: "warning", Icon: "wifiOff", Title: worst.Name + ": faollik past", Text: text, Link: childLink(child, worst.ID)})
		}
	} else {
		// Bola yo'q (maktab) yoki taqqoslashga yetarli emas — doira bo'yicha umumiy xulosa
		tone, title := "success", "Kompyuterlar faol"
		if avg < 60 {
			tone, title = "warning", "Faollik past"
		}
		text := fmt.Sprintf("Kompyuterlarning %s foizi onlayn: %s / %s.", fmtPct(avg), fmtInt(totals.Online), fmtInt(totals.Total))
		if t := activityDelta(totals); t != "" {
			text += " " + t
		}
		out = append(out, insight{Tone: tone, Icon: "trend", Title: title, Text: text})
	}

	// Ogohlantirishlar o'sishi: haftalik o'sish eng katta bola (yoki doira)
	growth := children
	if len(growth) == 0 {
		growth = []cmdNode{totals}
	}
	var hot *cmdNode
	for i := range growth {
		c := &growth[i]
		if c.Alerts7d >= 3 && c.Alerts7d > c.AlertsPrev7d && (hot == nil || c.Alerts7d-c.AlertsPrev7d > hot.Alerts7d-hot.AlertsPrev7d) {
			hot = c
		}
	}
	if hot != nil {
		prev := "oldingi haftada yo'q edi"
		if hot.AlertsPrev7d > 0 {
			prev = fmt.Sprintf("oldingi haftada %s ta, +%d%%", fmtInt(hot.AlertsPrev7d), (hot.Alerts7d-hot.AlertsPrev7d)*100/hot.AlertsPrev7d)
		}
		title := "Ogohlantirishlar ko'paydi"
		if hot.Name != "" {
			title = hot.Name + ": ogohlantirishlar ko'paydi"
		}
		out = append(out, insight{Tone: "error", Icon: "alert", Title: title,
			Text: fmt.Sprintf("Bir haftada %s ta ogohlantirish (%s), %s tasi hal qilinmagan.", fmtInt(hot.Alerts7d), prev, fmtInt(hot.OpenAlerts)), Link: "/alerts"})
	}

	for _, c := range checks {
		bad := c.Total - c.OK
		if bad <= 0 {
			continue
		}
		switch c.Key {
		case "tamper":
			out = append(out, insight{Tone: "error", Icon: "shield", Title: "Agent himoyasi buzilgan",
				Text: fmt.Sprintf("%s ta kompyuterda agent fayli, xizmati yoki sozlamasi buzilgani haqida hal qilinmagan ogohlantirish bor.", fmtInt(bad)), Link: "/alerts"})
		case "os":
			out = append(out, insight{Tone: "warning", Icon: "monitor", Title: "Eskirgan operatsion tizim",
				Text: fmt.Sprintf("%s ta kompyuterda Windows 7 / 8 yoki undan eski — xavfsizlik yangilanishi kelmaydi.", fmtInt(bad)), Link: "/devices"})
		case "agent":
			if float64(c.OK) < float64(c.Total)*0.9 {
				out = append(out, insight{Tone: "warning", Icon: "upload", Title: "Agent yangilanmagan",
					Text: fmt.Sprintf("%s ta kompyuterda agent eski versiyada (eng yangisi — %s).", fmtInt(bad), ag.Latest), Link: "/updates"})
			}
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// activityDelta — "bugun yoqilganlar kechagi shu vaqtdagidan N% ko'p/kam".
// Kecha minDevices dan kam kompyuter yoqilgan bo'lsa foiz shovqin bo'ladi — "" qaytaradi.
func activityDelta(n cmdNode) string {
	if n.ActiveYesterday < minDevices {
		return ""
	}
	d := float64(n.ActiveToday-n.ActiveYesterday) / float64(n.ActiveYesterday) * 100
	switch {
	case math.Abs(d) < 1:
		return "Bugun yoqilganlar kechagi shu vaqt darajasida."
	case d > 0:
		return fmt.Sprintf("Bugun yoqilganlar kechagi shu vaqtdagidan %s%% ko'p.", fmtPct(d))
	default:
		return fmt.Sprintf("Bugun yoqilganlar kechagi shu vaqtdagidan %s%% kam.", fmtPct(-d))
	}
}

// fmtPct — 72.84 → "72,8"; 74.0 → "74" (o'zbekcha o'nlik vergul).
func fmtPct(v float64) string {
	s := strconv.FormatFloat(math.Round(v*10)/10, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1)
}

// fmtInt — 4215 → "4 215" (minglar oralig'i — bo'linmaydigan bo'sh joy).
func fmtInt(v int64) string {
	s := strconv.FormatInt(v, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune('\u00a0')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
