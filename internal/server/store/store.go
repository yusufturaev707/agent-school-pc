// Package store — PostgreSQL ulanish puli, migratsiyalar va yordamchi funksiyalar.
//
// Turlari aniq so'rovlar `db` paketida (sqlc generatsiya qiladi, queries/*.sql dan).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/yusufturaev707/agent-school-pc/migrations"
)

// Open — ulanish puli.
//
// plan_cache_mode=force_custom_plan: scope filtrlari `($1 IS NULL OR col = $1)` ko'rinishida.
// Umumiy (generic) reja bunday shartda indeksni ishlatmasligi mumkin, custom reja esa har
// so'rovni aniq qiymatlar bilan rejalashtiradi.
func Open(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database_url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	cfg.ConnConfig.RuntimeParams["application_name"] = "school-server"
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	// PostgreSQL enum turlarini pgx'ga tanitamiz: ular massiv sifatida ham uzatiladi
	// (masalan unnest(@statuses::device_status[])), pgx esa noma'lum turni kodlay olmaydi.
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		for _, name := range enumTypes {
			t, err := conn.LoadType(ctx, name)
			if err != nil {
				return fmt.Errorf("%s turini yuklab bo'lmadi (migratsiya bajarilganmi?): %w", name, err)
			}
			conn.TypeMap().RegisterType(t)
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("PostgreSQL'ga ulanib bo'lmadi: %w", err)
	}
	return pool, nil
}

var enumTypes = []string{
	"device_status", "_device_status", "device_condition", "_device_condition",
	"device_os", "user_role",
}

// Migrate — bajarilmagan migratsiyalarni ishga tushiradi (goose, embed qilingan fayllar).
func Migrate(ctx context.Context, url string) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("database_url: %w", err)
	}
	sqlDB := stdlib.OpenDB(*cfg)
	defer sqlDB.Close()
	return migrateDB(ctx, sqlDB)
}

func migrateDB(ctx context.Context, sqlDB *sql.DB) error {
	// Advisory lock: bir nechta server instance'i bir vaqtda ishga tushsa ham
	// (systemd ExecStartPre=migrate) migratsiyalarni faqat bittasi bajaradi.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		fmt.Printf("migratsiya %s: %s (%s)\n", r.Source.Path, statusText(r), r.Duration.Round(1e6))
	}
	return err
}

func statusText(r *goose.MigrationResult) string {
	if r.Error != nil {
		return "XATO: " + r.Error.Error()
	}
	return "bajarildi"
}

// ---------------------------------------------------------------- UUID

// ParseUUID — "xxxxxxxx-xxxx-..." matnini pgtype.UUID ga o'giradi.
func ParseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, errors.New("noto'g'ri UUID")
	}
	return u, nil
}

// UUIDString — pgtype.UUID ni kanonik matn ko'rinishiga o'giradi.
func UUIDString(u pgtype.UUID) string {
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---------------------------------------------------------------- xatolar

// IsNoRows — so'rov hech qanday qator qaytarmadi.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsDataError — xato ma'lumotning o'zida (noto'g'ri qiymat, cheklov buzilgan):
// qayta urinish foyda bermaydi. Ulanish/server xatolarida esa qayta urinish kerak.
//
// SQLSTATE klasslari: 22 — data exception, 23 — integrity constraint violation.
func IsDataError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || len(pgErr.Code) < 2 {
		return false
	}
	class := pgErr.Code[:2]
	return class == "22" || class == "23"
}
