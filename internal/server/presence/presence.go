// Package presence — kompyuterlarning online / offline / "aloqa yo'q" holati.
//
// Masshtab: 500 000 kompyuter x har 60 soniyada heartbeat = ~8 300 xabar/s.
// Shuning uchun heartbeat PostgreSQL'ga YOZILMAYDI — faqat Redis'ga (pipeline bilan paketlab):
//
//	device:<id>:alive   = ulanish ID, TTL = alive_ttl (~90s). Muddati o'tsa — heartbeat yo'q
//	device:<id>:status  = joriy holat: online | offline | no_connection
//	devices:last_seen   = ZSET (score = unix vaqt): sweeper eskirganlarni shu yerdan topadi
//
// Holat qanday aniqlanadi:
//   - ulanish o'rnatildi (auth o'tdi)            -> online   (reason: connect)
//   - agent "shutdown" sababi bilan yopdi        -> offline  (kompyuter o'chirildi, Fast Startup ham)
//   - agent "sleep" sababi bilan yopdi           -> offline  (kompyuter uyquga ketdi; reason: sleep)
//   - agent "agent_stop" bilan yopdi             -> no_connection (agent to'xtadi)
//   - ulanish kutilmaganda uzildi               -> no_connection (internet yo'q, elektr o'chdi ...)
//   - heartbeat alive_ttl davomida kelmadi       -> no_connection (sweeper; server qulagan holat ham)
//
// no_connection — kompyuter yoniqmi yoki o'chiqmi NOMA'LUM degani (tok uzilganda ham shunday bo'ladi).
//
// PostgreSQL'ga faqat HOLAT O'ZGARISHI (status_events + devices.status) va
// `devices.last_seen_at` paketlab yoziladi. Holat o'zgarishi darhol Redis `dashboard`
// kanaliga ham chiqariladi — admin panel jonli yangilanadi.
//
// Redis 6.0 (Debian 11) ham qo'llab-quvvatlanadi: `SET ... GET` va `ZRANGE ... BYSCORE` faqat
// 6.2 dan bor, shuning uchun ularning o'rniga GETSET va ZRANGEBYSCORE ishlatiladi.
package presence

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Holatlar (DB'dagi device_status enum bilan bir xil).
const (
	Online       = "online"
	Offline      = "offline"
	NoConnection = "no_connection"
)

// Holat o'zgarishi sabablari (status_events.reason).
const (
	ReasonConnect    = "connect"    // ulanish o'rnatildi
	ReasonHeartbeat  = "heartbeat"  // sweeper "aloqa yo'q" degandan keyin heartbeat yana keldi
	ReasonShutdown   = "shutdown"   // kompyuter o'chirilmoqda (agent xabar berdi)
	ReasonSleep      = "sleep"      // kompyuter uyquga ketmoqda (agent xabar berdi)
	ReasonAgentStop  = "agent_stop" // agent xizmati to'xtatildi
	ReasonDisconnect = "disconnect" // ulanish kutilmaganda uzildi
	ReasonTimeout    = "timeout"    // heartbeat kelmay qoldi
)

const (
	lastSeenKey   = "devices:last_seen"
	sweeperLock   = "lock:presence_sweeper"
	sweepEvery    = 15 * time.Second
	sweepBatch    = 5000
	hbBatchSize   = 1000
	hbBatchWindow = 500 * time.Millisecond
	closedKeep    = time.Minute // yopilgan ulanish ID'si shuncha vaqt eslab turiladi (navbat bundan tez bo'shaydi)
)

func aliveKey(id string) string  { return "device:" + id + ":alive" }
func statusKey(id string) string { return "device:" + id + ":status" }

// disconnectScript — faqat SHU ulanish hali joriy bo'lsa holatni o'zgartiradi.
// Agent tez qayta ulangan bo'lsa (boshqa server instance'iga ham), alive kalitida yangi
// ulanish ID'si turadi — eski ulanishning uzilishi holatni buzmasligi kerak.
// Qaytaradi: oldingi holat ("" — yo'q edi) yoki nil (eski ulanish, hech narsa qilinmadi).
var disconnectScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur and cur ~= ARGV[1] then return false end
redis.call('DEL', KEYS[1])
redis.call('ZREM', KEYS[3], ARGV[3])
return redis.call('GETSET', KEYS[2], ARGV[2]) or ''
`)

// sweepScript — heartbeat muddati o'tgan kompyuterni "aloqa yo'q" deb belgilaydi.
// alive kaliti hali bor bo'lsa yoki score yangilangan bo'lsa — tegmaydi.
var sweepScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return false end
local score = redis.call('ZSCORE', KEYS[3], ARGV[1])
if score and tonumber(score) > tonumber(ARGV[2]) then return false end
redis.call('ZREM', KEYS[3], ARGV[1])
return redis.call('GETSET', KEYS[2], 'no_connection') or ''
`)

type heartbeat struct {
	dev    *model.Device
	connID string
	at     time.Time
}

type transition struct {
	at     time.Time
	device pgtype.UUID
	status string
	reason string
}

// Tracker — holat kuzatuvchisi. Bitta server instance'ida bitta nusxa.
type Tracker struct {
	rdb      *redis.Client
	pool     *pgxpool.Pool
	aliveTTL time.Duration
	log      *slog.Logger

	// FlushEvery — holatlar va last_seen PostgreSQL'ga shu oraliqda yoziladi (standart 10s).
	FlushEvery time.Duration

	hb chan heartbeat

	// hbMu — heartbeat paketini yozish va ulanish yopilishini navbatga soladi (closed'ni ham himoyalaydi).
	hbMu   sync.Mutex
	closed map[string]time.Time // yopilgan ulanishlar: ularning navbatdagi heartbeat'lari yozilmaydi

	mu          sync.Mutex
	transitions []transition
	lastSeen    map[pgtype.UUID]time.Time
}

func New(rdb *redis.Client, pool *pgxpool.Pool, aliveTTL time.Duration, log *slog.Logger) *Tracker {
	return &Tracker{
		rdb: rdb, pool: pool, aliveTTL: aliveTTL, log: log,
		FlushEvery: 10 * time.Second,
		hb:         make(chan heartbeat, 20000),
		lastSeen:   make(map[pgtype.UUID]time.Time),
		closed:     make(map[string]time.Time),
	}
}

// Connected — agent autentifikatsiyadan o'tdi.
func (t *Tracker) Connected(ctx context.Context, dev *model.Device, connID string) error {
	now := time.Now()
	pipe := t.rdb.Pipeline()
	pipe.Set(ctx, aliveKey(dev.ID), connID, t.aliveTTL)
	pipe.ZAdd(ctx, lastSeenKey, redis.Z{Score: float64(now.Unix()), Member: dev.ID})
	prev := pipe.GetSet(ctx, statusKey(dev.ID), Online)
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return err
	}
	t.markSeen(dev, now)
	if prev.Val() != Online {
		t.transition(ctx, dev, Online, ReasonConnect, now)
	}
	return nil
}

// Heartbeat — navbatga qo'yadi; Redis'ga paketlab (pipeline) yoziladi.
// Navbat to'lib ketsa heartbeat tashlab yuboriladi: keyingisi baribir keladi.
func (t *Tracker) Heartbeat(dev *model.Device, connID string) {
	select {
	case t.hb <- heartbeat{dev: dev, connID: connID, at: time.Now()}:
	default:
		t.log.Warn("heartbeat navbati to'la — tashlab yuborildi", "device", dev.ID)
	}
}

// Disconnected — ulanish yopildi. status: Offline yoki NoConnection.
func (t *Tracker) Disconnected(ctx context.Context, dev *model.Device, connID, status, reason string) {
	// Heartbeat'lar paketlab, ~0.5s kechikib yoziladi. Shu ulanishning navbatda qolgan heartbeat'i
	// "offline"ni ustidan yozib, o'chgan kompyuterni yana "online" qilib qo'ymasin.
	t.hbMu.Lock()
	t.closed[connID] = time.Now()
	t.hbMu.Unlock()

	res, err := disconnectScript.Run(ctx, t.rdb,
		[]string{aliveKey(dev.ID), statusKey(dev.ID), lastSeenKey}, connID, status, dev.ID).Result()
	if err == redis.Nil {
		return // bu eski ulanish — kompyuter allaqachon qayta ulangan
	}
	if err != nil {
		t.log.Error("disconnect: Redis xatosi", "device", dev.ID, "err", err)
		return
	}
	if prev, _ := res.(string); prev != status {
		t.transition(ctx, dev, status, reason, time.Now())
	}
}

// Live — kompyuterlarning Redis'dagi jonli holati (DB'dagi qiymat ~10s kechikishi mumkin).
// Topilmaganlari uchun bo'sh qator.
func (t *Tracker) Live(ctx context.Context, ids []string) []string {
	out := make([]string, len(ids))
	if len(ids) == 0 {
		return out
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = statusKey(id)
	}
	vals, err := t.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return out
	}
	for i, v := range vals {
		if s, ok := v.(string); ok {
			out[i] = s
		}
	}
	return out
}

// Run — fon ishlari: heartbeat paketlari, sweeper, PostgreSQL'ga yozish.
// ctx tugaganda oxirgi ma'lumotlarni yozib qaytadi.
func (t *Tracker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { t.heartbeatLoop(ctx) })
	wg.Go(func() { t.sweepLoop(ctx) })
	wg.Go(func() { t.flushLoop(ctx) })
	wg.Wait()
}

// ---------------------------------------------------------------- heartbeat

func (t *Tracker) heartbeatLoop(ctx context.Context) {
	batch := make([]heartbeat, 0, hbBatchSize)
	timer := time.NewTicker(hbBatchWindow)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case h := <-t.hb:
			batch = append(batch, h)
			if len(batch) < hbBatchSize {
				continue
			}
		case <-timer.C:
			if len(batch) == 0 {
				continue
			}
		}
		t.writeHeartbeats(ctx, batch)
		batch = batch[:0]
	}
}

func (t *Tracker) writeHeartbeats(ctx context.Context, batch []heartbeat) {
	t.hbMu.Lock()
	defer t.hbMu.Unlock()
	batch = slices.DeleteFunc(batch, func(h heartbeat) bool { _, ok := t.closed[h.connID]; return ok })
	maps.DeleteFunc(t.closed, func(_ string, at time.Time) bool { return time.Since(at) > closedKeep })
	if len(batch) == 0 {
		return
	}

	pipe := t.rdb.Pipeline()
	prev := make([]*redis.StringCmd, len(batch))
	for i, h := range batch {
		pipe.Set(ctx, aliveKey(h.dev.ID), h.connID, t.aliveTTL)
		pipe.ZAdd(ctx, lastSeenKey, redis.Z{Score: float64(h.at.Unix()), Member: h.dev.ID})
		prev[i] = pipe.GetSet(ctx, statusKey(h.dev.ID), Online)
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		t.log.Error("heartbeat: Redis xatosi", "n", len(batch), "err", err)
		return
	}
	for i, h := range batch {
		t.markSeen(h.dev, h.at)
		if prev[i].Val() != Online {
			t.transition(ctx, h.dev, Online, ReasonHeartbeat, h.at)
		}
	}
}

// ---------------------------------------------------------------- sweeper

func (t *Tracker) sweepLoop(ctx context.Context) {
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.sweep(ctx)
		}
	}
}

// sweep — heartbeat'i alive_ttl'dan beri kelmagan kompyuterlarni "aloqa yo'q" deb belgilaydi.
// Bir nechta server instance'i bo'lsa, Redis lock tufayli bir vaqtda faqat bittasi ishlaydi.
func (t *Tracker) sweep(ctx context.Context) {
	ok, err := t.rdb.SetNX(ctx, sweeperLock, "1", sweepEvery-time.Second).Result()
	if err != nil || !ok {
		return
	}
	deadline := time.Now().Add(-t.aliveTTL).Unix()
	for {
		stale, err := t.rdb.ZRangeByScore(ctx, lastSeenKey, &redis.ZRangeBy{
			Min: "-inf", Max: strconv.FormatInt(deadline, 10), Count: sweepBatch,
		}).Result()
		if err != nil {
			t.log.Error("sweeper: Redis xatosi", "err", err)
			return
		}
		for _, id := range stale {
			t.sweepOne(ctx, id, deadline)
		}
		if len(stale) < sweepBatch || ctx.Err() != nil {
			return
		}
	}
}

func (t *Tracker) sweepOne(ctx context.Context, id string, deadline int64) {
	res, err := sweepScript.Run(ctx, t.rdb, []string{aliveKey(id), statusKey(id), lastSeenKey}, id, deadline).Result()
	if err != nil {
		if err != redis.Nil {
			t.log.Error("sweeper: Redis xatosi", "device", id, "err", err)
		}
		return
	}
	if prev, _ := res.(string); prev != Online {
		return // allaqachon offline / no_connection edi
	}
	dev, err := t.lookup(ctx, id)
	if err != nil {
		t.log.Warn("sweeper: kompyuter topilmadi", "device", id, "err", err)
		return
	}
	t.transition(ctx, dev, NoConnection, ReasonTimeout, time.Now())
}

func (t *Tracker) lookup(ctx context.Context, id string) (*model.Device, error) {
	u, err := store.ParseUUID(id)
	if err != nil {
		return nil, err
	}
	row, err := db.New(t.pool).GetDeviceAuth(ctx, u)
	if err != nil {
		return nil, err
	}
	return &model.Device{UUID: u, ID: id, RegionID: row.RegionID, DistrictID: row.DistrictID, SchoolID: row.SchoolID}, nil
}

// ---------------------------------------------------------------- holat o'zgarishi

func (t *Tracker) markSeen(dev *model.Device, at time.Time) {
	t.mu.Lock()
	t.lastSeen[dev.UUID] = at
	t.mu.Unlock()
}

func (t *Tracker) transition(ctx context.Context, dev *model.Device, status, reason string, at time.Time) {
	t.mu.Lock()
	t.transitions = append(t.transitions, transition{at: at, device: dev.UUID, status: status, reason: reason})
	t.mu.Unlock()

	msg, _ := json.Marshal(model.DashboardEvent{
		Type: "status", DeviceID: dev.ID, Status: status, Reason: reason,
		TS: at.UTC().Format(time.RFC3339), RegionID: dev.RegionID, DistrictID: dev.DistrictID, SchoolID: dev.SchoolID,
	})
	if err := t.rdb.Publish(ctx, model.DashboardChannel, msg).Err(); err != nil {
		t.log.Warn("dashboard publish xatosi", "err", err)
	}
}

// ---------------------------------------------------------------- PostgreSQL

func (t *Tracker) flushLoop(ctx context.Context) {
	tick := time.NewTicker(t.FlushEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			// Oxirgi o'zgarishlar yo'qolmasin: yangi kontekst bilan qisqa muddatda yozamiz
			fctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			t.flush(fctx)
			cancel()
			return
		case <-tick.C:
			t.flush(ctx)
		}
	}
}

func (t *Tracker) flush(ctx context.Context) {
	t.mu.Lock()
	transitions, lastSeen := t.transitions, t.lastSeen
	t.transitions, t.lastSeen = nil, make(map[pgtype.UUID]time.Time, len(lastSeen))
	t.mu.Unlock()
	if len(transitions) == 0 && len(lastSeen) == 0 {
		return
	}

	if err := t.write(ctx, transitions, lastSeen); err != nil {
		t.log.Error("holatlarni DB'ga yozib bo'lmadi — keyingi safar qayta urinamiz", "err", err)
		t.mu.Lock()
		t.transitions = append(transitions, t.transitions...)
		for id, at := range lastSeen {
			if cur, ok := t.lastSeen[id]; !ok || cur.Before(at) {
				t.lastSeen[id] = at
			}
		}
		t.mu.Unlock()
	}
}

func (t *Tracker) write(ctx context.Context, transitions []transition, lastSeen map[pgtype.UUID]time.Time) error {
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if len(transitions) > 0 {
			ev := db.InsertStatusEventsParams{}
			latest := map[pgtype.UUID]transition{} // har kompyuter uchun eng oxirgi holat
			for _, tr := range transitions {
				ev.Times = append(ev.Times, tr.at)
				ev.DeviceIds = append(ev.DeviceIds, tr.device)
				ev.Statuses = append(ev.Statuses, db.DeviceStatus(tr.status))
				ev.Reasons = append(ev.Reasons, tr.reason)
				if cur, ok := latest[tr.device]; !ok || !tr.at.Before(cur.at) {
					latest[tr.device] = tr
				}
			}
			if err := q.InsertStatusEvents(ctx, ev); err != nil {
				return err
			}
			upd := db.UpdateDeviceStatusesParams{}
			for id, tr := range latest {
				upd.DeviceIds = append(upd.DeviceIds, id)
				upd.Statuses = append(upd.Statuses, db.DeviceStatus(tr.status))
				upd.Times = append(upd.Times, tr.at)
			}
			if err := q.UpdateDeviceStatuses(ctx, upd); err != nil {
				return err
			}
		}
		if len(lastSeen) > 0 {
			ls := db.UpdateLastSeenParams{}
			for id, at := range lastSeen {
				ls.DeviceIds = append(ls.DeviceIds, id)
				ls.Times = append(ls.Times, at)
			}
			if err := q.UpdateLastSeen(ctx, ls); err != nil {
				return err
			}
		}
		return nil
	})
}
