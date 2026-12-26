package analytics

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

// DeviceFacets — Kompyuterlar sahifasidagi filtrlar (katalog kesimlari; ekrandagi tartibda).
// Ro'yxat ham, raqamlar ham shu kesimlar bilan filtrlanadi — qoida bitta joyda.
var DeviceFacets = []string{
	"region", "district", "status", "condition", "os_name",
	"cpu_vendor", "cpu_gen", "cpu_model", "gpu_model", "gpu_type",
	"ram_size", "ram_type", "disk_type", "disk_size", "camera",
}

const (
	maxFacetValues = 200 // bitta faset uchun eng ko'p qiymat (qolgani "yana N ta" sifatida sanaladi)
	facetWorkers   = 4   // bir vaqtda bajariladigan faset so'rovlari
)

// DeviceFilter — "devices d" ustidagi filtr: faset qiymatlari, nom bo'yicha qidiruv va doira.
type DeviceFilter struct {
	Filters map[string][]string // kesim ID'si -> tanlangan kalitlar (bir kesim ichida — YOKI, kesimlar orasida — VA)
	Search  string              // kompyuter nomi (hostname) qismi
	Scope   Scope
}

// Validate — faqat DeviceFacets'dagi kesimlar va oqilona miqdordagi qiymatlar.
func (f DeviceFilter) Validate() error {
	for id, values := range f.Filters {
		if !slices.Contains(DeviceFacets, id) {
			return invalid("noma'lum filtr: %q", id)
		}
		if len(values) > 500 {
			return invalid("filtr qiymatlari juda ko'p: %q", id)
		}
	}
	if len(f.Search) > 100 {
		return invalid("qidiruv matni juda uzun")
	}
	return nil
}

// sqlArgs — parametrlangan SQL yig'uvchi ($1, $2 ...).
type sqlArgs struct{ list []any }

func (a *sqlArgs) add(v any) string {
	a.list = append(a.list, v)
	return "$" + strconv.Itoa(len(a.list))
}

// where — WHERE shartlari va kerakli JOIN'lar. skip — shu kesim filtri qo'llanmaydi
// (faset raqamlari: "boshqa filtrlar saqlansa, bu qiymatni tanlasam nechta bo'ladi").
func (f DeviceFilter) where(a *sqlArgs, skip string) ([]string, map[string]bool) {
	where := []string{"d.uninstalled_at IS NULL"}
	need := map[string]bool{}
	if f.Scope.RegionID != nil {
		where = append(where, "d.region_id = "+a.add(*f.Scope.RegionID))
	}
	if f.Scope.DistrictID != nil {
		where = append(where, "d.district_id = "+a.add(*f.Scope.DistrictID))
	}
	if f.Scope.SchoolID != nil {
		where = append(where, "d.school_id = "+a.add(*f.Scope.SchoolID))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		where = append(where, searchSQL(a, s))
	}
	ids := make([]string, 0, len(f.Filters))
	for id, values := range f.Filters {
		if id != skip && len(values) > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids) // SQL har safar bir xil (plan cache)
	for _, id := range ids {
		d := dimByID[id]
		where = append(where, "("+d.key+")::text = ANY("+a.add(f.Filters[id])+"::text[])")
		for _, j := range d.joins {
			need[j] = true
		}
	}
	return where, need
}

// searchSQL — qidiruv: kompyuter nomi, ichki va tashqi IP, MAC manzil yoki Machine UUID qismi.
// MAC ajratgichsiz ham topiladi: "e89c25" yoki "E8-9C-25" → "E8:9C:25:78:6E:5E".
func searchSQL(a *sqlArgs, s string) string {
	p := a.add(likeEscape(s))
	cond := []string{
		"d.hostname ILIKE '%' || " + p + " || '%'",
		"d.local_ip LIKE " + p + " || '%'", // IP — boshidan: "192.168.1." shu tarmoqdagilarni topadi
		"d.public_ip LIKE " + p + " || '%'",
		"d.machine_uuid ILIKE '%' || " + p + " || '%'",
	}
	if hex := macHex(s); len(hex) >= 4 {
		cond = append(cond, "replace(d.mac, ':', '') ILIKE '%' || "+a.add(hex)+" || '%'")
	}
	return "(" + strings.Join(cond, " OR ") + ")"
}

// macHex — "e8-9c:25.78" → "e89c2578"; MAC qismiga o'xshamasa (boshqa belgi bor) — "".
func macHex(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ':' || r == '-' || r == '.':
		case (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F'):
			b.WriteRune(r)
		default:
			return ""
		}
	}
	return b.String()
}

// likeEscape — foydalanuvchi matnidagi % va _ oddiy belgi bo'lib qoladi.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// DeviceSQL — ro'yxat so'rovi uchun: WHERE matni va argumentlar. Ro'yxat so'rovi region, district,
// school va hw JOIN'larini o'zi qiladi (shu taxalluslar bilan: r, ds, sc, hp).
func (f DeviceFilter) DeviceSQL() (string, []any) {
	var a sqlArgs
	where, _ := f.where(&a, "")
	return strings.Join(where, "\n  AND "), a.list
}

// FacetValue — faset qiymati va shu qiymatdagi kompyuterlar soni.
type FacetValue struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Meta  string `json:"meta,omitempty"`
	Count int64  `json:"count"`
}

// Facet — bitta filtr bo'limi.
type Facet struct {
	ID     string       `json:"id"`
	Label  string       `json:"label"`
	Values []FacetValue `json:"values"`
	More   int          `json:"more"` // ko'rsatilmagan qiymatlar soni (maxFacetValues dan ortig'i)
}

// Facets — har bir faset uchun qiymatlar va raqamlar. Har faset o'z filtrisiz, qolgan filtrlar bilan
// sanaladi — bir bo'limda bir nechta qiymatni tanlash (YOKI) mumkin bo'lib qoladi.
func Facets(ctx context.Context, pool *pgxpool.Pool, f DeviceFilter) ([]Facet, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	out := make([]Facet, len(DeviceFacets))
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(facetWorkers)
	for i, id := range DeviceFacets {
		g.Go(func() error {
			fc, err := facet(gctx, pool, f, dimByID[id])
			if err != nil {
				return fmt.Errorf("faset %s: %w", id, err)
			}
			out[i] = fc
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func facet(ctx context.Context, pool *pgxpool.Pool, f DeviceFilter, d *dimension) (Facet, error) {
	var a sqlArgs
	where, need := f.where(&a, d.ID)
	for _, j := range d.joins {
		need[j] = true
	}
	name, meta := d.key, "''"
	if d.name != "" {
		name = d.name
	}
	if d.meta != "" {
		meta = d.meta
	}
	// Tanlangan qiymatlar ro'yxat boshida turadi — chegaradan tashqarida qolib ketmasin
	selected := a.add(append([]string{}, f.Filters[d.ID]...))

	var sb strings.Builder
	sb.WriteString("SELECT k, l, x, n, count(*) OVER () AS total FROM (\n  SELECT (" + d.key + ")::text AS k, (" + name + ")::text AS l, (" + meta + ")::text AS x, count(*) AS n\n  FROM devices d")
	for _, j := range joinOrder {
		if need[j] {
			sb.WriteString("\n  " + joins[j])
		}
	}
	sb.WriteString("\n  WHERE " + strings.Join(where, "\n    AND "))
	sb.WriteString("\n  GROUP BY 1, 2, 3\n) t\nORDER BY (k = ANY(" + selected + "::text[])) DESC, n DESC, l\nLIMIT " + strconv.Itoa(maxFacetValues))

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return Facet{}, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // faqat o'qish
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '20s'"); err != nil {
		return Facet{}, err
	}
	rows, err := tx.Query(ctx, sb.String(), a.list...)
	if err != nil {
		return Facet{}, err
	}
	fc := Facet{ID: d.ID, Label: d.Label, Values: []FacetValue{}}
	total := 0
	for rows.Next() {
		var v FacetValue
		if err := rows.Scan(&v.Key, &v.Label, &v.Meta, &v.Count, &total); err != nil {
			rows.Close()
			return Facet{}, err
		}
		fc.Values = append(fc.Values, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Facet{}, err
	}
	fc.More = max(total-len(fc.Values), 0)
	return fc, nil
}
