package main

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Boshlang'ich ma'lumotlar: viloyatlar, tuman/maktablar va respublika darajasidagi `admin`.
//
// Haqiqiy tuman va maktablar ro'yxati rasmiy manbadan CSV orqali import qilinadi (-schools-csv).
// CSV formati (sarlavha bilan, UTF-8):
//
//	region_code,district_code,district_name,school_code,school_name
//
// CSV berilmasa — har viloyatga 2 ta tuman, har tumanga 3 ta namunaviy maktab (sinov uchun).

var regions = []struct{ code, name string }{
	{"qr", "Qoraqalpog'iston Respublikasi"},
	{"andijon", "Andijon viloyati"},
	{"buxoro", "Buxoro viloyati"},
	{"jizzax", "Jizzax viloyati"},
	{"qashqadaryo", "Qashqadaryo viloyati"},
	{"navoiy", "Navoiy viloyati"},
	{"namangan", "Namangan viloyati"},
	{"samarqand", "Samarqand viloyati"},
	{"surxondaryo", "Surxondaryo viloyati"},
	{"sirdaryo", "Sirdaryo viloyati"},
	{"toshvil", "Toshkent viloyati"},
	{"fargona", "Farg'ona viloyati"},
	{"xorazm", "Xorazm viloyati"},
	{"toshkent", "Toshkent shahri"},
}

func seed(args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	password := fs.String("admin-password", "", "`admin` foydalanuvchi paroli (kamida 10 belgi)")
	schoolsCSV := fs.String("schools-csv", "", "tuman va maktablar ro'yxati (CSV)")
	cfg, err := loadConfig(fs, args)
	if err != nil {
		return err
	}
	if len(*password) < 10 {
		return errors.New("-admin-password kamida 10 belgi bo'lishi kerak")
	}
	hash, err := auth.HashPassword(*password)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := store.Open(ctx, cfg.DatabaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		for _, r := range regions {
			if err := q.UpsertRegion(ctx, db.UpsertRegionParams{Code: r.code, Name: r.name}); err != nil {
				return err
			}
		}
		codes, err := q.ListRegionCodes(ctx)
		if err != nil {
			return err
		}
		regionByCode := make(map[string]int16, len(codes))
		for _, c := range codes {
			regionByCode[c.Code] = c.ID
		}

		if *schoolsCSV != "" {
			if err := importCSV(ctx, q, regionByCode, *schoolsCSV); err != nil {
				return err
			}
		} else if err := demoSchools(ctx, q, codes); err != nil {
			return err
		}
		return q.CreateAdminIfMissing(ctx, db.CreateAdminIfMissingParams{
			Username: "admin", PasswordHash: hash, FullName: "Respublika administratori",
		})
	})
	if err != nil {
		return err
	}
	fmt.Println("Seed tayyor. Login: admin (agar oldin yaratilgan bo'lsa, paroli o'zgarmadi)")
	return nil
}

func demoSchools(ctx context.Context, q *db.Queries, regions []db.ListRegionCodesRow) error {
	for _, r := range regions {
		for d := 1; d <= 2; d++ {
			name := strings.ToUpper(r.Code[:1]) + r.Code[1:]
			districtID, err := q.UpsertDistrict(ctx, db.UpsertDistrictParams{
				RegionID: r.ID, Code: fmt.Sprintf("t%d", d), Name: fmt.Sprintf("%s %d-tuman", name, d),
			})
			if err != nil {
				return err
			}
			for s := 1; s <= 3; s++ {
				if err := q.UpsertSchool(ctx, db.UpsertSchoolParams{
					DistrictID: districtID, Code: fmt.Sprintf("m%d", s), Name: fmt.Sprintf("%d-son umumta'lim maktabi", s),
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func importCSV(ctx context.Context, q *db.Queries, regionByCode map[string]int16, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	header, err := r.Read()
	if err != nil {
		return fmt.Errorf("CSV sarlavhasi: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")] = i // UTF-8 BOM (Excel)
	}
	for _, need := range []string{"region_code", "district_code", "district_name", "school_code", "school_name"} {
		if _, ok := col[need]; !ok {
			return fmt.Errorf("CSV'da %q ustuni yo'q", need)
		}
	}
	n := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		regionID, ok := regionByCode[rec[col["region_code"]]]
		if !ok {
			return fmt.Errorf("%d-qator: noma'lum region_code %q", n+2, rec[col["region_code"]])
		}
		districtID, err := q.UpsertDistrict(ctx, db.UpsertDistrictParams{
			RegionID: regionID, Code: rec[col["district_code"]], Name: rec[col["district_name"]],
		})
		if err != nil {
			return err
		}
		if err := q.UpsertSchool(ctx, db.UpsertSchoolParams{
			DistrictID: districtID, Code: rec[col["school_code"]], Name: rec[col["school_name"]],
		}); err != nil {
			return err
		}
		n++
	}
	fmt.Printf("CSV'dan %d ta maktab import qilindi\n", n)
	return nil
}
