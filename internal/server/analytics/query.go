package analytics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cheklovlar.
const (
	MaxMetrics    = 6
	MaxDimensions = 2
	MaxRangeDays  = 400
	MaxHourDays   = 31 // soatlik kesim (xom ma'lumot) uchun
	DefaultLimit  = 500
	MaxLimit      = 5000
	maxGroups     = 20000 // bitta manbadan o'qiladigan eng ko'p guruh
	queryTimeout  = 20 * time.Second
)

// ErrInvalid — so'rov katalogga mos emas (admin panelga 422 qaytadi).
var ErrInvalid = errors.New("noto'g'ri so'rov")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Request — admin paneldan keladigan so'rov.
type Request struct {
	Metrics    []string            `json:"metrics"`
	Dimensions []string            `json:"dimensions"`
	Filters    map[string][]string `json:"filters"`
	From       string              `json:"from"` // YYYY-MM-DD (Toshkent vaqti), shu kun ham kiradi
	To         string              `json:"to"`   // YYYY-MM-DD, shu kun ham kiradi
	Sort       string              `json:"sort"` // ko'rsatkich yoki kesim ID'si ("" — avtomatik)
	Desc       *bool               `json:"desc"`
	Limit      int                 `json:"limit"`
}

// Scope — foydalanuvchi doirasi (RBAC). nil — cheklov yo'q.
type Scope struct {
	RegionID   *int16
	DistrictID *int32
	SchoolID   *int32
}

// Column — natija ustuni.
type Column struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // dimension | metric
	Unit  Unit   `json:"unit,omitempty"`
	Time  bool   `json:"time,omitempty"`
}

// DimValue — kesim qiymati: kalit (filtr va drill-down uchun) va ko'rsatiladigan nom.
type DimValue struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Meta  string `json:"meta,omitempty"`
}

// Row — natija qatori. Values ko'rsatkichlar tartibida; null — shu kesimda ma'lumot yo'q.
type Row struct {
	Dims   []DimValue `json:"dims"`
	Values []*float64 `json:"values"`
}

// Result — so'rov natijasi.
type Result struct {
	Columns   []Column `json:"columns"`
	Rows      []Row    `json:"rows"`
	Total     int      `json:"total"`     // limitdan oldingi qatorlar soni
	Truncated bool     `json:"truncated"` // biror manbada guruhlar juda ko'p edi
	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
	TookMS    int64    `json:"took_ms"`
}

// plan — tekshirilgan so'rov.
type plan struct {
	metrics []*metric
	dims    []*dimension
	filters []filter
	from    time.Time
	to      time.Time // [from, to)
	hourly  bool
	sortCol int // Columns ichidagi indeks
	desc    bool
	limit   int
	snap    bool // faqat snapshot manbalar
}

type filter struct {
	dim    *dimension
	values []string
}

var tashkent = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		return time.FixedZone("UZT", 5*3600)
	}
	return loc
}()

// validate — so'rovni katalog bo'yicha tekshiradi.
func validate(req Request, now time.Time) (*plan, error) {
	p := &plan{}
	if len(req.Metrics) == 0 || len(req.Metrics) > MaxMetrics {
		return nil, invalid("1..%d ta ko'rsatkich tanlang", MaxMetrics)
	}
	if len(req.Dimensions) > MaxDimensions {
		return nil, invalid("ko'pi bilan %d ta kesim", MaxDimensions)
	}
	for _, id := range req.Metrics {
		m, ok := metricByID[id]
		if !ok {
			return nil, invalid("noma'lum ko'rsatkich: %q", id)
		}
		if slices.Contains(p.metrics, m) {
			return nil, invalid("ko'rsatkich takrorlangan: %q", id)
		}
		p.metrics = append(p.metrics, m)
	}
	p.snap = true
	for _, m := range p.metrics {
		if !sourceByID[m.Source].Snapshot {
			p.snap = false
		}
	}
	for _, id := range req.Dimensions {
		d, ok := dimByID[id]
		if !ok {
			return nil, invalid("noma'lum kesim: %q", id)
		}
		if slices.Contains(p.dims, d) {
			return nil, invalid("kesim takrorlangan: %q", id)
		}
		if d.Hour {
			p.hourly = true
		}
		p.dims = append(p.dims, d)
	}
	filterIDs := make([]string, 0, len(req.Filters))
	for id := range req.Filters {
		filterIDs = append(filterIDs, id)
	}
	slices.Sort(filterIDs) // SQL har safar bir xil bo'lsin (plan cache, testlar)
	for _, id := range filterIDs {
		values := req.Filters[id]
		d, ok := dimByID[id]
		if !ok {
			return nil, invalid("noma'lum filtr: %q", id)
		}
		if d.Time {
			return nil, invalid("vaqt kesimi filtr bo'la olmaydi (sanalarni from/to bilan bering): %q", id)
		}
		if len(values) == 0 {
			continue
		}
		if len(values) > 500 {
			return nil, invalid("filtr qiymatlari juda ko'p: %q", id)
		}
		p.filters = append(p.filters, filter{dim: d, values: values})
	}

	// Har bir ko'rsatkich manbasi tanlangan kesim va filtrlarni qo'llashi shart
	for _, m := range p.metrics {
		src := sourceByID[m.Source]
		for _, d := range p.dims {
			if !d.supports(src) {
				return nil, invalid("«%s» kesimi «%s» ko'rsatkichiga mos emas", d.Label, m.Label)
			}
		}
		for _, f := range p.filters {
			if !f.dim.supports(src) {
				return nil, invalid("«%s» filtri «%s» ko'rsatkichiga mos emas", f.dim.Label, m.Label)
			}
		}
	}

	// Vaqt oralig'i (snapshot ko'rsatkichlar uchun ishlatilmaydi)
	if err := p.parseRange(req.From, req.To, now); err != nil {
		return nil, err
	}

	// Saralash: aniq berilmasa — vaqt kesimi bo'yicha o'sish, aks holda birinchi ko'rsatkich bo'yicha kamayish
	p.sortCol = len(p.dims) // birinchi ko'rsatkich
	p.desc = true
	if len(p.dims) > 0 && p.dims[0].Time {
		p.sortCol, p.desc = 0, false
	}
	if req.Sort != "" {
		found := false
		for i, d := range p.dims {
			if d.ID == req.Sort {
				p.sortCol, p.desc, found = i, false, true
			}
		}
		for i, m := range p.metrics {
			if m.ID == req.Sort {
				p.sortCol, p.desc, found = len(p.dims)+i, true, true
			}
		}
		if !found {
			return nil, invalid("saralash ustuni tanlanmagan: %q", req.Sort)
		}
	}
	if req.Desc != nil {
		p.desc = *req.Desc
	}

	p.limit = req.Limit
	if p.limit <= 0 {
		p.limit = DefaultLimit
	}
	if p.limit > MaxLimit {
		return nil, invalid("limit ko'pi bilan %d", MaxLimit)
	}
	return p, nil
}

func (p *plan) parseRange(from, to string, now time.Time) error {
	today := time.Date(now.In(tashkent).Year(), now.In(tashkent).Month(), now.In(tashkent).Day(), 0, 0, 0, 0, tashkent)
	parse := func(s string, def time.Time) (time.Time, error) {
		if s == "" {
			return def, nil
		}
		t, err := time.ParseInLocation("2006-01-02", s, tashkent)
		if err != nil {
			return t, invalid("sana YYYY-MM-DD formatida bo'lsin: %q", s)
		}
		return t, nil
	}
	f, err := parse(from, today.AddDate(0, 0, -6))
	if err != nil {
		return err
	}
	t, err := parse(to, today)
	if err != nil {
		return err
	}
	if t.Before(f) {
		return invalid("`to` `from` dan oldin bo'lmasin")
	}
	days := int(t.Sub(f).Hours()/24+0.5) + 1
	if days > MaxRangeDays {
		return invalid("oraliq %d kundan oshmasin", MaxRangeDays)
	}
	if p.hourly && days > MaxHourDays {
		return invalid("soatlik kesimda oraliq %d kundan oshmasin", MaxHourDays)
	}
	p.from, p.to = f, t.AddDate(0, 0, 1)
	return nil
}

// columns — natija ustunlari.
func (p *plan) columns() []Column {
	cols := make([]Column, 0, len(p.dims)+len(p.metrics))
	for _, d := range p.dims {
		cols = append(cols, Column{ID: d.ID, Label: d.Label, Kind: "dimension", Time: d.Time})
	}
	for _, m := range p.metrics {
		cols = append(cols, Column{ID: m.ID, Label: m.Label, Kind: "metric", Unit: m.Unit})
	}
	return cols
}

// ---------------------------------------------------------------- SQL qurish

type built struct {
	sql  string
	args []any
}

// build — bitta manba uchun SQL. Ko'rsatkichlar shu manbaga tegishli bo'lishi kerak.
func build(p *plan, src *source, ms []*metric, sc Scope) built {
	from, timeCol := src.from, src.time
	if p.hourly && src.hourFrom != "" {
		from, timeCol = src.hourFrom, src.hourTime
	}
	local := "(" + timeCol + " AT TIME ZONE " + tz + ")"
	day := "date_trunc('day', " + local + ")"

	var b built
	arg := func(v any) string {
		b.args = append(b.args, v)
		return "$" + strconv.Itoa(len(b.args))
	}
	sub := func(expr string) string {
		return strings.ReplaceAll(expr, "{t}", local)
	}

	// Kerakli JOIN'lar (kesim va filtrlar uchun)
	need := map[string]bool{}
	for _, d := range p.dims {
		for _, j := range d.joins {
			need[j] = true
		}
	}
	for _, f := range p.filters {
		for _, j := range f.dim.joins {
			need[j] = true
		}
	}

	var sel []string
	for i, d := range p.dims {
		key := sub(d.key)
		name := key
		if d.name != "" {
			name = sub(d.name)
		}
		meta := "''"
		if d.meta != "" {
			meta = d.meta
		}
		n := strconv.Itoa(i)
		sel = append(sel, "("+key+")::text AS k"+n, "("+name+")::text AS l"+n, "("+meta+")::text AS x"+n)
	}
	for i, m := range ms {
		sel = append(sel, "("+strings.ReplaceAll(m.expr, "{day}", day)+")::float8 AS m"+strconv.Itoa(i))
	}

	where := slices.Clone(src.where)
	if !src.Snapshot {
		where = append(where, timeCol+" >= "+arg(p.from), timeCol+" < "+arg(p.to))
	}
	if sc.RegionID != nil {
		where = append(where, "d.region_id = "+arg(*sc.RegionID))
	}
	if sc.DistrictID != nil {
		where = append(where, "d.district_id = "+arg(*sc.DistrictID))
	}
	if sc.SchoolID != nil {
		where = append(where, "d.school_id = "+arg(*sc.SchoolID))
	}
	for _, f := range p.filters {
		where = append(where, "("+sub(f.dim.key)+")::text = ANY("+arg(f.values)+"::text[])")
	}

	var sb strings.Builder
	sb.WriteString("SELECT ")
	sb.WriteString(strings.Join(sel, ", "))
	sb.WriteString("\nFROM ")
	sb.WriteString(from)
	for _, j := range joinOrder {
		if need[j] {
			sb.WriteString("\n")
			sb.WriteString(joins[j])
		}
	}
	if len(where) > 0 {
		sb.WriteString("\nWHERE ")
		sb.WriteString(strings.Join(where, "\n  AND "))
	}
	if len(p.dims) > 0 {
		groups := make([]string, 0, len(p.dims)*3)
		for i := range p.dims {
			n := strconv.Itoa(i)
			groups = append(groups, "k"+n, "l"+n, "x"+n)
		}
		sb.WriteString("\nGROUP BY ")
		sb.WriteString(strings.Join(groups, ", "))
	}
	sb.WriteString("\nLIMIT ")
	sb.WriteString(strconv.Itoa(maxGroups + 1))
	b.sql = sb.String()
	return b
}

// ---------------------------------------------------------------- bajarish

// Run — so'rovni tekshiradi, har bir manba uchun alohida SQL bajaradi va natijalarni kesim bo'yicha birlashtiradi.
func Run(ctx context.Context, pool *pgxpool.Pool, req Request, sc Scope) (*Result, error) {
	start := time.Now()
	p, err := validate(req, start)
	if err != nil {
		return nil, err
	}

	// Ko'rsatkichlarni manba bo'yicha guruhlash (tartib saqlanadi)
	type group struct {
		src *source
		ms  []*metric
		idx []int // natijadagi ko'rsatkich indekslari
	}
	var groups []*group
	bySrc := map[string]*group{}
	for i, m := range p.metrics {
		g := bySrc[m.Source]
		if g == nil {
			g = &group{src: sourceByID[m.Source]}
			bySrc[m.Source] = g
			groups = append(groups, g)
		}
		g.ms = append(g.ms, m)
		g.idx = append(g.idx, i)
	}

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // faqat o'qish
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '20s'"); err != nil {
		return nil, err
	}

	res := &Result{Columns: p.columns()}
	merged := map[string]*Row{}
	var order []string
	for _, g := range groups {
		q := build(p, g.src, g.ms, sc)
		n, err := scan(ctx, tx, q, p, g.idx, merged, &order)
		if err != nil {
			return nil, fmt.Errorf("analytics (%s): %w", g.src.ID, err)
		}
		if n > maxGroups {
			res.Truncated = true
		}
	}

	rows := make([]Row, 0, len(order))
	for _, k := range order {
		rows = append(rows, *merged[k])
	}
	sortRows(rows, p)
	res.Total = len(rows)
	if len(rows) > p.limit {
		rows = rows[:p.limit]
	}
	res.Rows = rows
	if !p.snap {
		res.From = p.from.Format("2006-01-02")
		res.To = p.to.AddDate(0, 0, -1).Format("2006-01-02")
	}
	res.TookMS = time.Since(start).Milliseconds()
	return res, nil
}

func scan(ctx context.Context, tx pgx.Tx, q built, p *plan, idx []int, merged map[string]*Row, order *[]string) (int, error) {
	rows, err := tx.Query(ctx, q.sql, q.args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	nd, nm := len(p.dims), len(idx)
	strs := make([]*string, nd*3)
	vals := make([]*float64, nm)
	dest := make([]any, 0, nd*3+nm)
	for i := range strs {
		dest = append(dest, &strs[i])
	}
	for i := range vals {
		dest = append(dest, &vals[i])
	}

	n := 0
	for rows.Next() {
		n++
		if n > maxGroups {
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return n, err
		}
		dims := make([]DimValue, nd)
		keys := make([]string, nd)
		for i := range nd {
			dims[i] = DimValue{Key: deref(strs[i*3]), Label: deref(strs[i*3+1]), Meta: deref(strs[i*3+2])}
			keys[i] = dims[i].Key
		}
		k := strings.Join(keys, "\x1f")
		row := merged[k]
		if row == nil {
			row = &Row{Dims: dims, Values: make([]*float64, len(p.metrics))}
			merged[k] = row
			*order = append(*order, k)
		}
		for j, mi := range idx {
			if vals[j] != nil {
				v := *vals[j]
				row.Values[mi] = &v
			}
		}
	}
	return n, rows.Err()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// sortRows — tanlangan ustun bo'yicha; null qiymatlar har doim oxirida.
func sortRows(rows []Row, p *plan) {
	nd := len(p.dims)
	slices.SortStableFunc(rows, func(a, b Row) int {
		var c int
		if p.sortCol < nd {
			c = compareKeys(a.Dims[p.sortCol], b.Dims[p.sortCol])
		} else {
			x, y := a.Values[p.sortCol-nd], b.Values[p.sortCol-nd]
			switch {
			case x == nil && y == nil:
				c = 0
			case x == nil:
				return 1
			case y == nil:
				return -1
			case *x < *y:
				c = -1
			case *x > *y:
				c = 1
			}
		}
		if p.desc {
			c = -c
		}
		if c == 0 && nd > 0 && p.sortCol != 0 {
			c = compareKeys(a.Dims[0], b.Dims[0])
		}
		return c
	})
}

// compareKeys — raqamli kalitlar raqam sifatida (soat 9 < 10), qolganlari matn.
// Matnli kesimlarda (dastur nomi) ko'rsatiladigan nom bo'yicha.
func compareKeys(a, b DimValue) int {
	x, errX := strconv.ParseFloat(a.Key, 64)
	y, errY := strconv.ParseFloat(b.Key, 64)
	if errX == nil && errY == nil {
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	}
	return strings.Compare(a.Key, b.Key)
}

// Values — kesimning mavjud qiymatlari (filtr ro'yxati uchun), eng ko'p uchraydiganlari birinchi.
// Kesim manbaga xos bo'lsa (masalan, dastur nomi) — o'sha manbaning birinchi ko'rsatkichi bo'yicha sanaladi.
func Values(ctx context.Context, pool *pgxpool.Pool, dimID string, sc Scope, limit int) ([]DimValue, error) {
	d, ok := dimByID[dimID]
	if !ok || d.Time {
		return nil, invalid("noma'lum kesim: %q", dimID)
	}
	metricID := "devices"
	if len(d.Sources) > 0 {
		for _, m := range metrics {
			if m.Source == d.Sources[0] {
				metricID = m.ID
				break
			}
		}
	}
	today := time.Now().In(tashkent)
	req := Request{
		Metrics:    []string{metricID},
		Dimensions: []string{dimID},
		From:       today.AddDate(0, 0, -30).Format("2006-01-02"),
		To:         today.Format("2006-01-02"),
		Limit:      limit,
	}
	res, err := Run(ctx, pool, req, sc)
	if err != nil {
		return nil, err
	}
	out := make([]DimValue, len(res.Rows))
	for i, r := range res.Rows {
		out[i] = r.Dims[0]
	}
	return out, nil
}
