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
//
// PgBouncer (transaction rejimi) orqali: database_url ga default_query_exec_mode=cache_describe
// qo'shiladi (viaPooler ga qarang).
func Open(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database_url: %w", err)
	}
	if !viaPooler(cfg.ConnConfig) {
		// PgBouncer notanish startup parametrni rad etadi. U yerda bu kerak ham emas: nomsiz
		// so'rov har safar qayta tahlil qilinadi, ya'ni reja doim custom bo'ladi.
		cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	}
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

// viaPooler — ulanish PgBouncer kabi pooler orqalimi (transaction rejimi).
//
// U yerda har tranzaksiya boshqa server ulanishiga tushishi mumkin, shuning uchun sessiyaga bog'liq
// narsalar ishlamaydi: nomli prepared statement ("already exists", 42P05) va sessiya advisory lock'i.
// Belgisi — database_url dagi default_query_exec_mode: standart cache_statement'dan boshqa har qanday
// rejim nomli prepared statement ishlatmaydi. Tavsiya etilgani — cache_describe.
func viaPooler(cfg *pgx.ConnConfig) bool {
	return cfg.DefaultQueryExecMode != pgx.QueryExecModeCacheStatement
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
	return migrateDB(ctx, sqlDB, viaPooler(cfg))
}

func migrateDB(ctx context.Context, sqlDB *sql.DB, pooled bool) error {
	locker, err := migrationLock(pooled)
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, locker)
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		fmt.Printf("migratsiya %s: %s (%s)\n", r.Source.Path, statusText(r), r.Duration.Round(1e6))
	}
	return err
}

// migrationLock — bir nechta server instance'i bir vaqtda ishga tushsa ham (systemd
// ExecStartPre=migrate) migratsiyalarni faqat bittasi bajaradi. Odatda sessiya advisory lock'i;
// pooler orqali u boshqa ulanishda "osilib" qolishi mumkin, shuning uchun goose_lock jadvali.
func migrationLock(pooled bool) (goose.ProviderOption, error) {
	if pooled {
		l, err := lock.NewPostgresTableLocker()
		if err != nil {
			return nil, err
		}
		return goose.WithLocker(l), nil
	}
	l, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	return goose.WithSessionLocker(l), nil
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
