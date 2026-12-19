package analytics

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 15, 12, 0, 0, 0, tashkent)

func TestValidateRejects(t *testing.T) {
	cases := map[string]Request{
		"ko'rsatkichsiz":         {},
		"noma'lum ko'rsatkich":   {Metrics: []string{"drop table"}},
		"noma'lum kesim":         {Metrics: []string{"devices"}, Dimensions: []string{"x"}},
		"takror kesim":           {Metrics: []string{"devices"}, Dimensions: []string{"os", "os"}},
		"3 ta kesim":             {Metrics: []string{"devices"}, Dimensions: []string{"os", "region", "status"}},
		"snapshotda vaqt kesimi": {Metrics: []string{"devices"}, Dimensions: []string{"day"}},
		"manbaga mos emas":       {Metrics: []string{"uptime_hours"}, Dimensions: []string{"app"}},
		"filtr manbaga mos emas": {Metrics: []string{"devices"}, Filters: map[string][]string{"alert_kind": {"x"}}},
		"vaqt filtri":            {Metrics: []string{"uptime_hours"}, Filters: map[string][]string{"day": {"2026-01-01"}}},
		"noto'g'ri sana":         {Metrics: []string{"uptime_hours"}, From: "15.03.2026"},
		"teskari oraliq":         {Metrics: []string{"uptime_hours"}, From: "2026-03-10", To: "2026-03-01"},
		"juda uzun oraliq":       {Metrics: []string{"uptime_hours"}, From: "2024-01-01", To: "2026-03-01"},
		"soatlikda uzun oraliq":  {Metrics: []string{"uptime_hours"}, Dimensions: []string{"hour_of_day"}, From: "2026-01-01", To: "2026-03-01"},
		"tanlanmagan saralash":   {Metrics: []string{"devices"}, Sort: "online"},
		"katta limit":            {Metrics: []string{"devices"}, Limit: MaxLimit + 1},
	}
	for name, req := range cases {
		if _, err := validate(req, now); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: xato kutilgan edi, keldi: %v", name, err)
		}
	}
}

func TestValidateDefaults(t *testing.T) {
	p, err := validate(Request{Metrics: []string{"uptime_hours"}, Dimensions: []string{"day"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	// Standart oraliq — oxirgi 7 kun (bugun ham)
	if got := p.from.Format("2006-01-02"); got != "2026-03-09" {
		t.Errorf("from = %s", got)
	}
	if got := p.to.Format("2006-01-02"); got != "2026-03-16" {
		t.Errorf("to = %s (eksklyuziv)", got)
	}
	// Vaqt kesimi — xronologik tartib
	if p.sortCol != 0 || p.desc {
		t.Errorf("saralash: col=%d desc=%v", p.sortCol, p.desc)
	}
	p, _ = validate(Request{Metrics: []string{"devices", "online"}, Dimensions: []string{"region"}}, now)
	if p.sortCol != 1 || !p.desc || p.limit != DefaultLimit {
		t.Errorf("saralash: col=%d desc=%v limit=%d", p.sortCol, p.desc, p.limit)
	}
}

func TestBuildIsParameterized(t *testing.T) {
	evil := "x'); DROP TABLE devices; --"
	p, err := validate(Request{
		Metrics:    []string{"app_hours", "app_devices"},
		Dimensions: []string{"app", "ram_size"},
		Filters:    map[string][]string{"os": {evil}, "region": {"3"}},
		From:       "2026-03-01", To: "2026-03-10",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	region := int16(3)
	b := build(p, sourceByID["apps"], p.metrics, Scope{RegionID: &region})
	if strings.Contains(b.sql, evil) || strings.Contains(b.sql, "DROP") {
		t.Fatalf("foydalanuvchi qiymati SQL matniga tushdi:\n%s", b.sql)
	}
	for _, want := range []string{"FROM app_usage_daily f", "LEFT JOIN device_hw_profile hp", "d.region_id = $3", "= ANY($4::text[])", "= ANY($5::text[])", "GROUP BY k0, l0, x0, k1, l1, x1"} {
		if !strings.Contains(b.sql, want) {
			t.Errorf("SQL'da %q yo'q:\n%s", want, b.sql)
		}
	}
	// $1, $2 — oraliq; $3 — doira; keyin filtrlar (tartiblangan: os, region)
	if len(b.args) != 5 {
		t.Fatalf("args = %v", b.args)
	}
	if b.args[2] != region {
		t.Errorf("doira parametri: %v", b.args[2])
	}
	if v, ok := b.args[3].([]string); !ok || v[0] != evil {
		t.Errorf("filtr parametri: %v", b.args[3])
	}
}

func TestBuildHourly(t *testing.T) {
	p, err := validate(Request{Metrics: []string{"active_devices"}, Dimensions: []string{"hour_of_day"}, From: "2026-03-15", To: "2026-03-15"}, now)
	if err != nil {
		t.Fatal(err)
	}
	b := build(p, sourceByID["uptime"], p.metrics, Scope{})
	if !strings.Contains(b.sql, "FROM uptime_samples f") || !strings.Contains(b.sql, "extract(hour FROM (f.time AT TIME ZONE 'Asia/Tashkent'))") {
		t.Errorf("soatlik manba ishlatilmadi:\n%s", b.sql)
	}
	// Snapshot manbada vaqt sharti bo'lmaydi
	p, _ = validate(Request{Metrics: []string{"devices"}, Dimensions: []string{"os"}}, now)
	b = build(p, sourceByID["devices"], p.metrics, Scope{})
	if len(b.args) != 0 || !strings.Contains(b.sql, "d.uninstalled_at IS NULL") {
		t.Errorf("snapshot so'rovi:\n%s %v", b.sql, b.args)
	}
}

func TestCatalogConsistent(t *testing.T) {
	for _, m := range metrics {
		if sourceByID[m.Source] == nil {
			t.Errorf("%s: manba %q yo'q", m.ID, m.Source)
		}
	}
	for _, d := range dimensions {
		for _, s := range d.Sources {
			if sourceByID[s] == nil {
				t.Errorf("%s: manba %q yo'q", d.ID, s)
			}
		}
		for _, j := range d.joins {
			if joins[j] == "" {
				t.Errorf("%s: join %q yo'q", d.ID, j)
			}
		}
	}
	if len(metricByID) != len(metrics) || len(dimByID) != len(dimensions) || len(sourceByID) != len(sources) {
		t.Error("takrorlangan ID bor")
	}
}

func TestSortRows(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	rows := []Row{
		{Dims: []DimValue{{Key: "10"}}, Values: []*float64{f(1)}},
		{Dims: []DimValue{{Key: "9"}}, Values: []*float64{nil}},
		{Dims: []DimValue{{Key: "2"}}, Values: []*float64{f(5)}},
	}
	p := &plan{dims: []*dimension{dimByID["hour_of_day"]}, sortCol: 0}
	sortRows(rows, p)
	if rows[0].Dims[0].Key != "2" || rows[1].Dims[0].Key != "9" {
		t.Errorf("raqamli kalit tartibi: %+v", rows)
	}
	p.sortCol, p.desc = 1, true
	sortRows(rows, p)
	if rows[0].Dims[0].Key != "2" || rows[2].Dims[0].Key != "9" {
		t.Errorf("null oxirida bo'lishi kerak: %+v", rows)
	}
}
