package main

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

const repoCSV = "../../deploy/data/uz-schools.csv"

// TestRepoCSV — deploy/data/uz-schools.csv admin panel qoidalariga mos (internal/server/api/org.go):
// kodlar formati, nom uzunligi, takrorsiz kodlar, koordinatalar O'zbekiston ichida.
func TestRepoCSV(t *testing.T) {
	f, err := os.Open(repoCSV)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"region_code", "district_code", "district_name", "school_code", "school_name", "latitude", "longitude"}
	for i, h := range want {
		if rows[0][i] != h {
			t.Fatalf("sarlavha %v; kutilgan %v", rows[0], want)
		}
	}
	regionCodes := map[string]bool{}
	for _, r := range regions {
		regionCodes[r.code] = true
	}
	districtRe := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,15}$`)
	schoolRe := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)
	validName := func(s string) bool { n := utf8.RuneCountInString(s); return n >= 2 && n <= 200 }

	districts := map[string]string{} // kod → viloyat (tuman kodi butun mamlakatda takrorlanmasin)
	schools := map[string]bool{}
	nSchools := 0
	for i, r := range rows[1:] {
		line := i + 2
		if !regionCodes[r[0]] {
			t.Fatalf("%d-qator: region_code %q", line, r[0])
		}
		if !districtRe.MatchString(r[1]) || !validName(r[2]) {
			t.Fatalf("%d-qator: tuman %q %q", line, r[1], r[2])
		}
		if reg, ok := districts[r[1]]; ok && reg != r[0] {
			t.Fatalf("%d-qator: tuman kodi %s ikki viloyatda", line, r[1])
		}
		districts[r[1]] = r[0]
		if r[3] == "" {
			continue
		}
		if !schoolRe.MatchString(r[3]) || !validName(r[4]) {
			t.Fatalf("%d-qator: maktab %q %q", line, r[3], r[4])
		}
		if schools[r[3]] {
			t.Fatalf("%d-qator: maktab kodi takror %s", line, r[3])
		}
		schools[r[3]] = true
		if _, _, err := csvLocation(r, map[string]int{"latitude": 5, "longitude": 6}); err != nil {
			t.Fatalf("%d-qator: %v", line, err)
		}
		nSchools++
	}
	if len(districts) != 199 || nSchools < 5000 {
		t.Fatalf("%d tuman, %d maktab — kutilgan 199 tuman va 5000+ maktab", len(districts), nSchools)
	}
}

// TestImportCSV — import (faqat tuman qatori, maktab, koordinata, qayta import) haqiqiy PostgreSQL'da.
// SCHOOL_TEST_DATABASE_URL berilmasa o'tkazib yuboriladi; o'zgarishlar oxirida bekor qilinadi.
func TestImportCSV(t *testing.T) {
	url := os.Getenv("SCHOOL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SCHOOL_TEST_DATABASE_URL berilmagan")
	}
	ctx := context.Background()
	if err := store.Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	pool, err := store.Open(ctx, url, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	path := filepath.Join(t.TempDir(), "s.csv")
	csvText := "region_code,district_code,district_name,school_code,school_name,latitude,longitude\n" +
		"sirdaryo,T-IMP-1,Import tumani,,,,\n" + // faqat tuman
		"sirdaryo,T-IMP-2,Import ikki tumani,osm-n1,1-son maktab,40.5,68.7\n" +
		"sirdaryo,T-IMP-2,Import ikki tumani,osm-n2,2-son maktab,,\n"
	if err := os.WriteFile(path, []byte(csvText), 0o600); err != nil {
		t.Fatal(err)
	}

	errRollback := errors.New("rollback")
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		_, byCode, err := upsertRegions(ctx, q)
		if err != nil {
			return err
		}
		if err := importCSV(ctx, tx, q, byCode, path); err != nil {
			return err
		}
		// admin xaritada joylashuvni aniqlagan — qayta import uni o'zgartirmasligi kerak
		if _, err := tx.Exec(ctx, `UPDATE schools SET latitude = 40.1, longitude = 68.1 WHERE code = 'osm-n1'`); err != nil {
			return err
		}
		if err := importCSV(ctx, tx, q, byCode, path); err != nil { // qayta import — takrorlanmaydi
			return err
		}
		var districts, schools, located int
		var lat float64
		if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM districts WHERE code LIKE 'T-IMP-%'),
			(SELECT count(*) FROM schools s JOIN districts d ON d.id = s.district_id WHERE d.code LIKE 'T-IMP-%'),
			(SELECT count(*) FROM schools s JOIN districts d ON d.id = s.district_id WHERE d.code LIKE 'T-IMP-%' AND s.latitude IS NOT NULL),
			(SELECT latitude FROM schools WHERE code = 'osm-n1')`).Scan(&districts, &schools, &located, &lat); err != nil {
			return err
		}
		if districts != 2 || schools != 2 || located != 1 || lat != 40.1 {
			t.Errorf("tuman=%d maktab=%d koordinatali=%d lat=%v; kutilgan 2, 2, 1, 40.1", districts, schools, located, lat)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}

	bad := filepath.Join(t.TempDir(), "bad.csv")
	_ = os.WriteFile(bad, []byte("region_code,district_code,district_name,school_code,school_name\nsirdaryo,T-IMP-3,X tumani,osm-n9,\n"), 0o600)
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		_, byCode, _ := upsertRegions(ctx, q)
		if err := importCSV(ctx, tx, q, byCode, bad); err == nil {
			t.Error("school_code bor, school_name yo'q — xato kutilgan")
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
}
