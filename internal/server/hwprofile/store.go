package hwprofile

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Refresh — kompyuterning joriy komponentlaridan profilni qayta hisoblab, device_hw_profile'ga yozadi.
//
// cameraKnown — agent kamerani tekshiradimi (Inventory.Caps). false bo'lsa, ro'yxatda kamera
// yo'qligi "kamera yo'q" degani emas: has_camera o'zgartirilmaydi (yangi qatorda NULL — noma'lum).
func Refresh(ctx context.Context, tx db.DBTX, deviceID pgtype.UUID, cameraKnown bool) error {
	rows, err := tx.Query(ctx, `SELECT kind, model, vendor, type, coalesce(capacity_bytes, 0)
		FROM hardware_components WHERE device_id = $1 AND removed_at IS NULL ORDER BY id`, deviceID)
	if err != nil {
		return err
	}
	comps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Component, error) {
		var c Component
		err := r.Scan(&c.Kind, &c.Model, &c.Vendor, &c.Type, &c.CapacityBytes)
		return c, err
	})
	if err != nil {
		return err
	}
	p := Derive(comps)
	var camera *bool
	if cameraKnown {
		v := p.Cameras > 0
		camera = &v
	}
	_, err = tx.Exec(ctx, `INSERT INTO device_hw_profile
		(device_id, cpu_vendor, cpu_gen, cpu_gen_sort, cpu_model, gpu_model, gpu_vendor, gpu_type,
		 ram_gb, ram_type, disk_type, disk_gb, has_camera, logic, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, now())
		ON CONFLICT (device_id) DO UPDATE SET
			cpu_vendor = EXCLUDED.cpu_vendor, cpu_gen = EXCLUDED.cpu_gen, cpu_gen_sort = EXCLUDED.cpu_gen_sort,
			cpu_model = EXCLUDED.cpu_model, gpu_model = EXCLUDED.gpu_model, gpu_vendor = EXCLUDED.gpu_vendor,
			gpu_type = EXCLUDED.gpu_type, ram_gb = EXCLUDED.ram_gb, ram_type = EXCLUDED.ram_type,
			disk_type = EXCLUDED.disk_type, disk_gb = EXCLUDED.disk_gb,
			has_camera = coalesce(EXCLUDED.has_camera, device_hw_profile.has_camera),
			logic = EXCLUDED.logic, updated_at = now()`,
		deviceID, p.CPUVendor, p.CPUGen, p.CPUGenSort, p.CPUModel, p.GPUModel, p.GPUVendor, p.GPUType,
		p.RAMGB, p.RAMType, p.DiskType, p.DiskGB, camera, Logic)
	return err
}

// Backfill — profili yo'q yoki eski mantiq bilan hisoblangan kompyuterlarni qayta hisoblaydi
// (migratsiyadan keyin va Logic oshirilganda). Server ishga tushganda fonda chaqiriladi;
// bir nechta server instance'i bir vaqtda ishlasa ham xavfsiz (upsert).
func Backfill(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	const batch = 500
	start, total := time.Now(), 0
	for {
		rows, err := pool.Query(ctx, `SELECT d.id FROM devices d
			LEFT JOIN device_hw_profile p ON p.device_id = d.id
			WHERE p.device_id IS NULL OR p.logic < $1
			LIMIT $2`, Logic, batch)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			for _, id := range ids {
				if err := Refresh(ctx, tx, id, false); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("uskuna profili: %w", err)
		}
		total += len(ids)
	}
	if total > 0 {
		log.Info("uskuna profillari hisoblandi", "devices", total, "took", time.Since(start).Round(time.Millisecond))
	}
	return nil
}
