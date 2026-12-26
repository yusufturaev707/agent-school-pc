package ingest

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Writer — hodisalarni yig'ib, har `interval` da yoki `size` ta to'planganda bitta
// tranzaksiyada yozadi (vaqt qatorlari — pgx.CopyFrom bilan). Ack faqat COMMIT'dan keyin.
//
// Backpressure: navbat cheklangan. DB sekinlashsa Submit bloklanadi -> ulanishning o'qish
// goroutine'i to'xtaydi -> TCP oynasi to'ladi -> agent yuborishni sekinlashtiradi.
// Hodisalar agent buferida xavfsiz kutib turadi.
type Writer struct {
	pool     *pgxpool.Pool
	rdb      *redis.Client
	in       chan Item
	size     int
	interval time.Duration
	log      *slog.Logger
}

func NewWriter(pool *pgxpool.Pool, rdb *redis.Client, size int, interval time.Duration, log *slog.Logger) *Writer {
	return &Writer{
		pool: pool, rdb: rdb, size: size, interval: interval, log: log,
		in: make(chan Item, 2*size),
	}
}

// Submit — hodisani navbatga qo'yadi. Navbat to'la bo'lsa joy bo'shaguncha kutadi.
func (w *Writer) Submit(ctx context.Context, it Item) error {
	select {
	case w.in <- it:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run — asosiy tsikl. ctx tugagach navbatda qolganlarni yozib qaytadi.
func (w *Writer) Run(ctx context.Context) {
	batch := make([]Item, 0, w.size)
	tick := time.NewTicker(w.interval)
	defer tick.Stop()
	for {
		select {
		case it := <-w.in:
			batch = append(batch, it)
			if len(batch) < w.size {
				continue
			}
		case <-tick.C:
			if len(batch) == 0 {
				continue
			}
		case <-ctx.Done():
			// Graceful shutdown: navbatdagilarni ham olib, oxirgi marta yozamiz
		drain:
			for {
				select {
				case it := <-w.in:
					batch = append(batch, it)
				default:
					break drain
				}
			}
			if len(batch) > 0 {
				fctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				w.flush(fctx, batch)
				cancel()
			}
			return
		}
		w.flush(ctx, batch)
		batch = batch[:0]
	}
}

// flush — paketni bitta tranzaksiyada yozadi. Xato bo'lsa hodisalarni birma-bir qayta yozadi:
// buzuq hodisa (ma'lumot xatosi) ack qilinib tashlanadi, qolganlari yoziladi.
// Ulanish xatosida esa ack yuborilmaydi — agent keyinroq qayta yuboradi.
func (w *Writer) flush(ctx context.Context, batch []Item) {
	start := time.Now()
	var alerts []model.DashboardEvent
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		var err error
		alerts, err = writeBatch(ctx, tx, batch)
		return err
	})
	if err == nil {
		w.ack(batch)
		w.publish(ctx, alerts)
		w.log.Debug("paket yozildi", "n", len(batch), "took", time.Since(start))
		return
	}

	w.log.Warn("paketni yozib bo'lmadi — hodisalar birma-bir yoziladi", "n", len(batch), "err", err)
	for _, it := range batch {
		one := []Item{it}
		var a []model.DashboardEvent
		err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			var err error
			a, err = writeBatch(ctx, tx, one)
			return err
		})
		switch {
		case err == nil:
			w.ack(one)
			w.publish(ctx, a)
		case store.IsDataError(err):
			w.log.Error("hodisa tashlab yuborildi (ma'lumot xatosi)", "device", it.Dev.ID, "event_id", it.EventID, "err", err)
			w.ack(one)
		default:
			w.log.Error("hodisani yozib bo'lmadi — agent qayta yuboradi", "device", it.Dev.ID, "err", err)
		}
	}
}

// ack — ulanish bo'yicha guruhlab yuboradi (bitta xabarda ko'pi bilan MaxEventsPerAck ta ID).
func (w *Writer) ack(items []Item) {
	byConn := map[Acker][]string{}
	for _, it := range items {
		if it.Acker != nil {
			byConn[it.Acker] = append(byConn[it.Acker], it.EventID)
		}
	}
	for conn, ids := range byConn {
		for len(ids) > 0 {
			n := min(len(ids), protocol.MaxEventsPerAck)
			conn.Ack(ids[:n])
			ids = ids[n:]
		}
	}
}

func (w *Writer) publish(ctx context.Context, events []model.DashboardEvent) {
	for _, e := range events {
		msg, _ := json.Marshal(e)
		if err := w.rdb.Publish(ctx, model.DashboardChannel, msg).Err(); err != nil {
			w.log.Warn("dashboard publish xatosi", "err", err)
			return
		}
	}
}

// ---------------------------------------------------------------- yozish

// writeBatch — barcha hodisalarni tranzaksiya ichida yozadi.
// Qaytaradi: yangi qo'shilgan ogohlantirishlar (dashboard'ga yuborish uchun).
func writeBatch(ctx context.Context, tx pgx.Tx, items []Item) ([]model.DashboardEvent, error) {
	var power, uptime, apps, logs [][]any
	for _, it := range items {
		switch {
		case it.Power != nil:
			power = append(power, []any{it.TS, it.Dev.UUID, truncate(it.Power.Kind, 32), it.UUID})
		case it.Uptime != nil:
			u := it.Uptime
			uptime = append(uptime, []any{u.Start, u.End, it.Dev.UUID, int32(u.End.Sub(u.Start) / time.Second), it.UUID})
		case it.AppUsage != nil:
			a := it.AppUsage
			apps = append(apps, []any{a.Start, a.End, it.Dev.UUID, truncate(a.App, 260), truncate(a.Path, 1024), int32(a.Seconds), it.UUID})
		case it.AgentLog != nil:
			l := it.AgentLog
			attrs, _ := json.Marshal(l.Attrs)
			if l.Attrs == nil {
				attrs = []byte("{}")
			}
			level := l.Level
			if level == "" {
				level = "ERROR"
			}
			logs = append(logs, []any{it.TS, it.Dev.UUID, truncate(level, 10), truncate(l.Msg, 2000), attrs, it.UUID})
		}
	}

	series := []struct {
		table   string
		columns []string
		rows    [][]any
	}{
		{"power_events", []string{"time", "device_id", "kind", "event_id"}, power},
		{"uptime_samples", []string{"time", "end_time", "device_id", "seconds", "event_id"}, uptime},
		{"app_usage", []string{"time", "end_time", "device_id", "app_name", "exe_path", "duration_sec", "event_id"}, apps},
		{"agent_logs", []string{"time", "device_id", "level", "message", "attrs", "event_id"}, logs},
	}
	for _, s := range series {
		if err := copyIgnoreDuplicates(ctx, tx, s.table, s.columns, s.rows); err != nil {
			return nil, err
		}
	}

	q := db.New(tx)
	var alerts []model.DashboardEvent
	for _, it := range items {
		var err error
		switch {
		case it.Tamper != nil:
			err = addAlert(ctx, q, it, "tamper", it.Tamper.What, it.Tamper, &alerts)
		case it.HWAlert != nil:
			details := map[string]any{"change": it.HWAlert.Change, "kind": it.HWAlert.Kind, "old": it.HWAlert.Old, "new": it.HWAlert.New}
			err = addAlert(ctx, q, it, "hardware", it.HWAlert.Change, details, &alerts)
		case it.UpdateStatus != nil:
			err = saveUpdateStatus(ctx, q, it, &alerts)
		case it.AgentStatus != nil:
			s := it.AgentStatus
			err = q.UpdateAgentStatus(ctx, db.UpdateAgentStatusParams{
				ID: it.Dev.UUID, AgentVersion: truncate(s.AgentVersion, 32),
				OsVersion: truncate(s.OSVersion, 255), Hostname: truncate(s.Hostname, 255),
				MachineUuid: validUUID(s.MachineUUID), LocalIp: validIP(s.LocalIP),
				Mac: validMAC(s.MAC), NetIface: truncate(s.NetIface, 128),
			})
		case it.Inventory != nil:
			err = saveInventory(ctx, tx, q, it)
		}
		if err != nil {
			return nil, err
		}
	}
	return alerts, nil
}

// copyIgnoreDuplicates — COPY o'zi ON CONFLICT'ni qo'llamaydi. Shuning uchun avval vaqtinchalik
// jadvalga COPY (eng tez yo'l), keyin bitta INSERT ... SELECT ... ON CONFLICT DO NOTHING.
func copyIgnoreDuplicates(ctx context.Context, tx pgx.Tx, table string, columns []string, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	tmp := "tmp_" + table
	// Jadval nomlari kod ichidagi konstantalar — foydalanuvchi matni SQL'ga tushmaydi.
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE IF NOT EXISTS "+tmp+" (LIKE "+table+") ON COMMIT DELETE ROWS"); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{tmp}, columns, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = pgx.Identifier{c}.Sanitize()
	}
	cols := strings.Join(quoted, ", ")
	_, err := tx.Exec(ctx, "INSERT INTO "+table+" ("+cols+") SELECT "+cols+" FROM "+tmp+" ON CONFLICT DO NOTHING")
	return err
}

func addAlert(ctx context.Context, q *db.Queries, it Item, category, kind string, details any, out *[]model.DashboardEvent) error {
	if kind == "" {
		kind = "unknown"
	}
	kind = truncate(kind, 64)
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	id, err := q.InsertAlert(ctx, db.InsertAlertParams{
		DeviceID: it.Dev.UUID, RegionID: it.Dev.RegionID, DistrictID: it.Dev.DistrictID, SchoolID: it.Dev.SchoolID,
		Category: category, Kind: kind, Details: raw, EventID: it.UUID, OccurredAt: it.TS,
	})
	if store.IsNoRows(err) {
		return nil // dublikat (qayta yuborilgan hodisa) — ogohlantirish allaqachon bor
	}
	if err != nil {
		return err
	}
	*out = append(*out, model.DashboardEvent{
		Type: "alert", DeviceID: it.Dev.ID, AlertID: id, Category: category, Kind: kind,
		TS: it.TS.UTC().Format(time.RFC3339), RegionID: it.Dev.RegionID, DistrictID: it.Dev.DistrictID, SchoolID: it.Dev.SchoolID,
	})
	return nil
}

func saveUpdateStatus(ctx context.Context, q *db.Queries, it Item, alerts *[]model.DashboardEvent) error {
	u := it.UpdateStatus
	if u.Result == protocol.UpdateFailed || u.Result == protocol.UpdateRolledBack {
		if err := addAlert(ctx, q, it, "update", u.Result, u, alerts); err != nil {
			return err
		}
	}
	result := u.Result
	if result == "" {
		result = "unknown"
	}
	return q.InsertUpdateEvent(ctx, db.InsertUpdateEventParams{
		DeviceID: it.Dev.UUID, RegionID: it.Dev.RegionID, DistrictID: it.Dev.DistrictID, SchoolID: it.Dev.SchoolID,
		FromVersion: truncate(u.FromVersion, 32), ToVersion: truncate(u.ToVersion, 32),
		Result: truncate(result, 32), Reason: truncate(u.Reason, 500), EventID: it.UUID, OccurredAt: it.TS,
	})
}

func saveInventory(ctx context.Context, tx pgx.Tx, q *db.Queries, it Item) error {
	inv := it.Inventory
	if inv.Hardware != nil {
		if _, err := SaveHardware(ctx, tx, it.Dev.UUID, inv.Hardware, it.TS, inv.Caps); err != nil {
			return err
		}
	}
	if inv.Peripherals != nil {
		if err := SavePeripherals(ctx, q, it.Dev.UUID, inv.Peripherals, it.TS); err != nil {
			return err
		}
	}
	if inv.Software != nil && inv.Software.Hash != "" {
		current, err := q.GetSoftwareHash(ctx, it.Dev.UUID)
		if err != nil {
			return err
		}
		if current == nil || *current != inv.Software.Hash {
			return SaveSoftware(ctx, q, it.Dev.UUID, inv.Software, it.TS)
		}
	}
	return nil
}
