package presence

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
)

// TestSweep — heartbeat to'xtaganda (ulanish yopilmasdan: masalan server qulagan) kompyuter
// "aloqa yo'q" ga o'tadi, tirik kompyuterga esa tegilmaydi. Haqiqiy PostgreSQL va Redis kerak
// (e2e testdagi o'zgaruvchilar bilan bir xil; Redis DB'dagi shu test kalitlari o'zgaradi).
func TestSweep(t *testing.T) {
	dbURL, redisURL := os.Getenv("SCHOOL_TEST_DATABASE_URL"), os.Getenv("SCHOOL_TEST_REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("SCHOOL_TEST_DATABASE_URL va SCHOOL_TEST_REDIS_URL berilmagan")
	}
	ctx := context.Background()
	if err := store.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := store.Open(ctx, dbURL, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ropts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ropts)
	defer rdb.Close()

	tr := New(rdb, pool, 90*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	code := strconv.FormatInt(time.Now().UnixNano()%1e13, 36) // regions.code <= 16 belgi
	newDevice := func(name string) *model.Device {
		t.Helper()
		d := &model.Device{}
		err := pool.QueryRow(ctx, `
			WITH r AS (INSERT INTO regions (code, name) VALUES ($1, 'Test') RETURNING id),
			     d AS (INSERT INTO districts (region_id, code, name) SELECT id, 'd', 'Test' FROM r RETURNING id, region_id),
			     s AS (INSERT INTO schools (district_id, code, name) SELECT id, 's', 'Test' FROM d RETURNING id, district_id)
			INSERT INTO devices (school_id, district_id, region_id, hostname, os, token_hash)
			SELECT s.id, d.id, d.region_id, $2, 'windows', $3 FROM s JOIN d ON d.id = s.district_id
			RETURNING id, region_id, district_id, school_id`,
			code+name, name, []byte(code+name)).Scan(&d.UUID, &d.RegionID, &d.DistrictID, &d.SchoolID)
		if err != nil {
			t.Fatal(err)
		}
		d.ID = store.UUIDString(d.UUID)
		return d
	}
	dead, alive := newDevice("dead"), newDevice("live")
	defer rdb.Del(ctx, statusKey(dead.ID), aliveKey(dead.ID), statusKey(alive.ID), aliveKey(alive.ID))
	defer rdb.ZRem(ctx, lastSeenKey, dead.ID, alive.ID)

	for _, d := range []*model.Device{dead, alive} {
		if err := tr.Connected(ctx, d, "conn-1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := tr.Live(ctx, []string{dead.ID, alive.ID}); got[0] != Online || got[1] != Online {
		t.Fatalf("ulangandan keyin: %v", got)
	}

	// "dead": alive kaliti muddati tugagan, oxirgi heartbeat 10 daqiqa oldin
	rdb.Del(ctx, aliveKey(dead.ID))
	rdb.ZAdd(ctx, lastSeenKey, redis.Z{Score: float64(time.Now().Add(-10 * time.Minute).Unix()), Member: dead.ID})
	rdb.Del(ctx, sweeperLock)
	tr.sweep(ctx)

	if got := tr.Live(ctx, []string{dead.ID, alive.ID}); got[0] != NoConnection || got[1] != Online {
		t.Fatalf("sweep'dan keyin: %v", got)
	}
	last := tr.transitions[len(tr.transitions)-1]
	if last.device != dead.UUID || last.status != NoConnection || last.reason != ReasonTimeout {
		t.Errorf("oxirgi holat o'zgarishi: %+v", last)
	}

	// Heartbeat qaytsa — yana onlayn
	tr.writeHeartbeats(ctx, []heartbeat{{dev: dead, connID: "conn-2", at: time.Now()}})
	if got := tr.Live(ctx, []string{dead.ID}); got[0] != Online {
		t.Errorf("heartbeat'dan keyin: %v", got)
	}

	// Kompyuter o'chdi, lekin uning oxirgi heartbeat'i hali navbatda edi — holatni buzmasin
	tr.Disconnected(ctx, dead, "conn-2", Offline, ReasonShutdown)
	tr.writeHeartbeats(ctx, []heartbeat{{dev: dead, connID: "conn-2", at: time.Now()}, {dev: alive, connID: "conn-1", at: time.Now()}})
	if got := tr.Live(ctx, []string{dead.ID, alive.ID}); got[0] != Offline || got[1] != Online {
		t.Errorf("yopilgan ulanishning kechikkan heartbeat'idan keyin: %v", got)
	}
	if n := rdb.Exists(ctx, aliveKey(dead.ID)).Val(); n != 0 {
		t.Error("o'chgan kompyuterning alive kaliti qayta paydo bo'ldi")
	}
	// Qayta yoqildi: yangi ulanishning heartbeat'i odatdagidek qabul qilinadi
	tr.writeHeartbeats(ctx, []heartbeat{{dev: dead, connID: "conn-3", at: time.Now()}})
	if got := tr.Live(ctx, []string{dead.ID}); got[0] != Online {
		t.Errorf("yangi ulanishdan keyin: %v", got)
	}
}
