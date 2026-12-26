// Package e2e — uchidan-uchigacha test: haqiqiy agent klienti (wsclient + bufer) haqiqiy
// server komponentlariga (REST, /ws/agent, /ws/dashboard, batch writer, presence) ulanadi.
//
// PostgreSQL/TimescaleDB va Redis kerak — environment orqali beriladi, aks holda test o'tkazib yuboriladi:
//
//	SCHOOL_TEST_DATABASE_URL=postgres://school:school@127.0.0.1:55432/school?sslmode=disable
//	SCHOOL_TEST_REDIS_URL=redis://127.0.0.1:56379/15     (test bu Redis DB'ni tozalaydi!)
//	go test ./internal/server/e2e/ -v
package e2e

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/events"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/wsclient"
	"github.com/yusufturaev707/agent-school-pc/internal/server/api"
	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/commands"
	"github.com/yusufturaev707/agent-school-pc/internal/server/hwprofile"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ingest"
	"github.com/yusufturaev707/agent-school-pc/internal/server/presence"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ws"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const enrollToken = "test-enroll-token-0123456789"

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	rdb    *redis.Client
	srv    *httptest.Server
	agents *ws.AgentHandler
	pub    ed25519.PublicKey
	jwt    string
	suffix string
}

func setup(t *testing.T) *env {
	dbURL, redisURL := os.Getenv("SCHOOL_TEST_DATABASE_URL"), os.Getenv("SCHOOL_TEST_REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("SCHOOL_TEST_DATABASE_URL va SCHOOL_TEST_REDIS_URL berilmagan")
	}
	ctx := context.Background()
	if err := store.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := store.Open(ctx, dbURL, 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ropts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ropts)
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	signer := auth.NewSigner(priv)
	jwt := auth.JWT{Secret: []byte("e2e-secret-e2e-secret-e2e-secret!!"), TTL: time.Hour}

	tracker := presence.New(rdb, pool, 90*time.Second, log)
	tracker.FlushEvery = 300 * time.Millisecond
	writer := ingest.NewWriter(pool, rdb, 100, 100*time.Millisecond, log)
	bus := commands.NewBus(rdb, log)
	agents := &ws.AgentHandler{Pool: pool, Presence: tracker, Writer: writer, Commands: bus, Conns: ws.NewManager(), Log: log}
	dashboard := &ws.DashboardHub{Pool: pool, RDB: rdb, JWT: jwt, Log: log}
	rest := &api.Server{
		Pool: pool, Presence: tracker, Commands: bus, Signer: signer, JWT: jwt, EnrollToken: enrollToken,
		HeartbeatInterval: 30 * time.Second, AliveTTL: 90 * time.Second, UninstallCodeTTL: time.Hour, Log: log,
	}
	mux := http.NewServeMux()
	rest.Register(mux)
	mux.Handle("GET /ws/agent", agents)
	mux.Handle("GET /ws/dashboard", dashboard)
	srv := httptest.NewServer(mux)

	workCtx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { tracker.Run(workCtx) })
	wg.Go(func() { writer.Run(workCtx) })
	wg.Go(func() { dashboard.Run(workCtx) })
	wg.Go(func() { bus.Listen(workCtx, agents.OnCommandSignal) })
	t.Cleanup(func() {
		agents.Shutdown(5 * time.Second)
		dashboard.Shutdown()
		srv.Close()
		stop()
		wg.Wait()
	})

	// Har test o'z ierarxiyasi va admini bilan (bir DB'da qayta ishga tushirsa ham to'qnashmaydi)
	e := &env{t: t, pool: pool, rdb: rdb, srv: srv, agents: agents, pub: pub, suffix: strconv.FormatInt(time.Now().UnixNano()%1e13, 36)}
	hash, _ := auth.HashPassword("admin-password-123")
	e.exec(`INSERT INTO regions (code, name) VALUES ('r` + e.suffix + `', 'Test viloyat')`)
	e.exec(`INSERT INTO districts (region_id, code, name) SELECT id, 'd1', 'Test tuman' FROM regions WHERE code = 'r` + e.suffix + `'`)
	e.exec(`INSERT INTO schools (district_id, code, name) SELECT d.id, 's1', 'Test maktab' FROM districts d JOIN regions r ON r.id = d.region_id WHERE r.code = 'r` + e.suffix + `'`)
	e.exec(`INSERT INTO users (username, password_hash, full_name, role, role_id) VALUES ($1, $2, 'Admin', 'republic', (SELECT id FROM roles WHERE code = 'admin'))`, "admin"+e.suffix, hash)

	var login struct {
		AccessToken string `json:"access_token"`
	}
	e.call("POST", "/api/auth/login", "", map[string]string{"username": "admin" + e.suffix, "password": "admin-password-123"}, 200, &login)
	e.jwt = login.AccessToken
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// call — HTTP so'rov. auth: "" — admin JWT, "enroll" — X-Enroll-Token, boshqa — device token.
func (e *env) call(method, path, authz string, body any, wantStatus int, out any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	switch {
	case authz == "enroll":
		req.Header.Set("X-Enroll-Token", enrollToken)
	case authz != "":
		req.Header.Set("Authorization", "Bearer "+authz)
	case e.jwt != "":
		req.Header.Set("Authorization", "Bearer "+e.jwt)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		e.t.Fatalf("%s %s: status %d (kutilgan %d): %s", method, path, resp.StatusCode, wantStatus, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			e.t.Fatalf("%s %s: javob JSON emas: %s", method, path, data)
		}
	}
}

func (e *env) wsURL(path string) string { return "ws" + strings.TrimPrefix(e.srv.URL, "http") + path }

func (e *env) schoolID() int32 {
	var id int32
	err := e.pool.QueryRow(context.Background(),
		`SELECT s.id FROM schools s JOIN districts d ON d.id = s.district_id JOIN regions r ON r.id = d.region_id WHERE r.code = $1`,
		"r"+e.suffix).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

type enrolled struct {
	DeviceID         string `json:"device_id"`
	DeviceToken      string `json:"device_token"`
	CommandPublicKey string `json:"command_public_key"`
	HeartbeatSec     int    `json:"heartbeat_interval_sec"`
}

func (e *env) enroll(hostname string) enrolled {
	var out enrolled
	e.call("POST", "/api/agent/enroll", "enroll", map[string]any{
		"school_id": e.schoolID(), "hostname": hostname, "os": "windows", "os_version": "Windows 11",
		"agent_version": "1.0.0",
		"hardware": []protocol.HardwareComponent{
			{Kind: protocol.HWCPU, Model: "Intel i5", Serial: "CPU1"},
			{Kind: protocol.HWRAM, Model: "DDR4 8GB", Serial: "RAM1", Slot: "DIMM0", CapacityBytes: 8 << 30},
		},
	}, 200, &out)
	return out
}

// waitFor — shart bajarilguncha kutadi (ko'pi bilan 10 soniya).
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("kutilgan holat bo'lmadi: %s", what)
}

// dashboard — admin panel WebSocket'iga ulanadi va kelgan xabarlarni kanalga uzatadi.
func (e *env) dashboard(ctx context.Context) <-chan map[string]any {
	c, _, err := websocket.Dial(ctx, e.wsURL("/ws/dashboard"), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	auth, _ := json.Marshal(map[string]string{"type": "auth", "token": e.jwt})
	if err := c.Write(ctx, websocket.MessageText, auth); err != nil {
		e.t.Fatal(err)
	}
	out := make(chan map[string]any, 100)
	go func() {
		defer c.CloseNow()
		for {
			_, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			out <- m
		}
	}()
	return out
}

func expectDashboard(t *testing.T, ch <-chan map[string]any, match func(map[string]any) bool, what string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case m := <-ch:
			t.Logf("dashboard: %v", m)
			if match(m) {
				return
			}
		case <-timeout:
			t.Fatalf("dashboard xabari kelmadi: %s", what)
		}
	}
}

func (e *env) redisStatus(deviceID string) string {
	v, _ := e.rdb.Get(context.Background(), "device:"+deviceID+":status").Result()
	return v
}

// ---------------------------------------------------------------- testlar

func TestAgentLifecycle(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dash := e.dashboard(ctx)
	expectDashboard(t, dash, func(m map[string]any) bool { return m["type"] == "auth_ok" }, "auth_ok")

	dev := e.enroll("PC-01")
	if e.count(`SELECT count(*) FROM hardware_components WHERE device_id = $1`, dev.DeviceID) != 2 {
		t.Fatal("enrollment hardware snapshot saqlanmadi")
	}
	pub, err := protocol.ParsePublicKey(dev.CommandPublicKey)
	if err != nil || !pub.Equal(e.pub) {
		t.Fatal("command public key noto'g'ri")
	}

	// --- agent: bufer + emitter + WebSocket klient
	buf, err := buffer.Open(t.TempDir()+"/buffer.db", 64<<20, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	emit := &events.Emitter{Buffer: buf, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	now := time.Now().UTC().Truncate(time.Second)
	emit.EmitAt(protocol.KindPower, now.Add(-10*time.Minute), protocol.PowerPayload{Kind: protocol.PowerBoot})
	emit.EmitAt(protocol.KindUptime, now.Add(-5*time.Minute), protocol.UptimePayload{Start: now.Add(-5 * time.Minute), End: now})
	emit.EmitAt(protocol.KindAppUsage, now.Add(-4*time.Minute), protocol.AppUsagePayload{App: "chrome.exe", Path: `C:\chrome.exe`, Start: now.Add(-4 * time.Minute), End: now.Add(-1 * time.Minute), Seconds: 180})
	emit.Emit(protocol.KindTamper, protocol.TamperPayload{What: "helper_killed", Detail: "test"})
	emit.Emit(protocol.KindUpdateStatus, protocol.UpdateStatusPayload{FromVersion: "1.0.0", ToVersion: "1.1.0", Result: protocol.UpdateRolledBack, Reason: "health check"})
	emit.Emit(protocol.KindAgentStatus, protocol.AgentStatusPayload{AgentVersion: "1.0.1", OSVersion: "Windows 11 23H2", Hostname: "PC-01-NEW"})
	emit.Emit(protocol.KindAgentLog, protocol.AgentLogPayload{Level: "ERROR", Msg: "sinov xatosi", Attrs: map[string]any{"k": "v"}})
	emit.Emit("future_kind", map[string]string{"x": "y"}) // noma'lum tur: ack qilinib tashlanishi kerak
	emit.Inventory(nil, &protocol.SoftwareList{Hash: "h1", Items: []protocol.SoftwareItem{{Name: "7-Zip", Version: "23.01"}, {Name: "Chrome", Version: "120"}}})
	emit.HWAlert(protocol.HWAlert{Change: protocol.HWRemoved, Kind: protocol.HWRAM, Old: &protocol.HardwareComponent{Kind: protocol.HWRAM, Serial: "RAM1"}})

	commandsCh := make(chan string, 4)
	shutdown := false
	var mu sync.Mutex
	agentCtx, stopAgent := context.WithCancel(ctx)
	client := wsclient.New(wsclient.Options{
		URL: e.wsURL("/ws/agent"), DeviceID: dev.DeviceID, Token: dev.DeviceToken, Version: "1.0.0",
		Buffer: buf, HeartbeatInterval: func() time.Duration { return 30 * time.Second },
		HealthFile: t.TempDir() + "/health", OnCommand: func(s string) { commandsCh <- s },
		IsShutdown: func() bool { mu.Lock(); defer mu.Unlock(); return shutdown },
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	agentDone := make(chan struct{})
	go func() { _ = client.Run(agentCtx); close(agentDone) }()

	// --- online: Redis + dashboard
	expectDashboard(t, dash, func(m map[string]any) bool {
		return m["type"] == "status" && m["device_id"] == dev.DeviceID && m["status"] == "online"
	}, "online holati")
	if s := e.redisStatus(dev.DeviceID); s != "online" {
		t.Fatalf("Redis holati %q", s)
	}

	// --- barcha hodisalar ack qilinib buferdan o'chadi
	waitFor(t, "bufer bo'shashi (hamma hodisa ack qilindi)", func() bool { n, _, _ := buf.Stats(); return n == 0 })
	checks := map[string]int{
		`SELECT count(*) FROM power_events WHERE device_id = $1`:                                            1,
		`SELECT count(*) FROM uptime_samples WHERE device_id = $1 AND seconds = 300`:                        1,
		`SELECT count(*) FROM app_usage WHERE device_id = $1 AND app_name = 'chrome.exe'`:                   1,
		`SELECT count(*) FROM agent_logs WHERE device_id = $1`:                                              1,
		`SELECT count(*) FROM device_alerts WHERE device_id = $1`:                                           3, // tamper, update, hardware
		`SELECT count(*) FROM agent_update_events WHERE device_id = $1 AND result = 'rolled_back'`:          1,
		`SELECT count(*) FROM installed_software WHERE device_id = $1`:                                      2,
		`SELECT count(*) FROM software_changes WHERE device_id = $1`:                                        0, // birinchi snapshot
		`SELECT count(*) FROM devices WHERE id = $1 AND agent_version = '1.0.1' AND hostname = 'PC-01-NEW'`: 1,
	}
	for sql, want := range checks {
		if got := e.count(sql, dev.DeviceID); got != want {
			t.Errorf("%s = %d, kutilgan %d", sql, got, want)
		}
	}
	expectDashboard(t, dash, func(m map[string]any) bool { return m["type"] == "alert" && m["category"] == "tamper" }, "tamper alert")

	// --- dublikat: ack yo'lda yo'qolsa agent hodisani qayta yuboradi — DB'da ikkinchi qator paydo bo'lmaydi
	ev, _ := protocol.NewEvent(protocol.KindPower, now.Add(-9*time.Minute), protocol.PowerPayload{Kind: protocol.PowerWake})
	raw, _ := protocol.Encode(ev)
	for range 2 { // ikkinchi marta — "ack kelmagan" deb qayta yuborilgan nusxa
		_ = buf.Append(buffer.Critical, ev.TS, raw)
		waitFor(t, "hodisa ack qilinishi", func() bool { n, _, _ := buf.Stats(); return n == 0 })
	}
	if got := e.count(`SELECT count(*) FROM power_events WHERE device_id = $1`, dev.DeviceID); got != 2 {
		t.Fatalf("power_events = %d, kutilgan 2 (dublikat yozilmasligi kerak)", got)
	}

	// --- software o'zgarishi tarixga yoziladi
	emit.Inventory(nil, &protocol.SoftwareList{Hash: "h2", Items: []protocol.SoftwareItem{{Name: "7-Zip", Version: "24.00"}, {Name: "Chrome", Version: "120"}}})
	waitFor(t, "ikkinchi software snapshot", func() bool {
		return e.count(`SELECT count(*) FROM software_changes WHERE device_id = $1`, dev.DeviceID) == 2 // 24.00 installed + 23.01 removed
	})

	// --- REST: kartochka, ro'yxat, timeline, statistika
	var card map[string]any
	e.call("GET", "/api/devices/"+dev.DeviceID, "", nil, 200, &card)
	if card["status"] != "online" || card["school_name"] != "Test maktab" {
		t.Fatalf("kartochka: %v", card)
	}
	var list struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	e.call("GET", "/api/devices?q=PC-01", "", nil, 200, &list)
	if list.Total < 1 {
		t.Fatalf("ro'yxat: %+v", list)
	}
	q := fmt.Sprintf("?from=%s&to=%s", now.Add(-time.Hour).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339))
	var tl struct {
		Segments []map[string]any `json:"segments"`
		Totals   map[string]int   `json:"totals"`
	}
	e.call("GET", "/api/devices/"+dev.DeviceID+"/timeline"+q, "", nil, 200, &tl)
	// Uptime bo'lagi (5 daqiqa) ulanishdan OLDIN — "yoniq, aloqa yo'q"; oxirgi segment — "on" (hozir ulangan)
	if tl.Totals["on_no_connection"] != 300 || len(tl.Segments) == 0 || tl.Segments[len(tl.Segments)-1]["state"] != "on" {
		t.Fatalf("timeline: %+v", tl)
	}
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	var summary struct {
		Totals   map[string]any   `json:"totals"`
		Children []map[string]any `json:"children"`
	}
	e.call("GET", fmt.Sprintf("/api/stats/summary%s&level=region&id=%d", q, regionID), "", nil, 200, &summary)
	if summary.Totals["total"] != float64(1) || len(summary.Children) != 1 {
		t.Fatalf("summary: %+v", summary)
	}
	for _, path := range []string{"/hardware", "/software", "/software/changes", "/usage" + q, "/uptime" + q + "&bucket=hour"} {
		e.call("GET", "/api/devices/"+dev.DeviceID+path, "", nil, 200, nil)
	}
	e.call("GET", "/api/stats/top-apps"+q, "", nil, 200, nil)
	e.call("GET", "/api/stats/alerts"+q, "", nil, 200, nil)
	e.call("GET", "/api/stats/agent-versions"+q, "", nil, 200, nil)
	e.call("GET", "/api/hierarchy/node?level=region&id="+fmt.Sprint(regionID), "", nil, 200, nil)
	e.call("GET", "/api/hierarchy/children", "", nil, 200, nil)

	// --- imzolangan buyruq Redis orqali agentga yetadi
	e.call("POST", "/api/devices/"+dev.DeviceID+"/commands", "", map[string]any{"command": "config", "args": map[string]any{"log_level": "debug"}}, 200, nil)
	e.call("POST", "/api/devices/"+dev.DeviceID+"/commands", "", map[string]any{"command": "config", "args": map[string]any{"secret": 1}}, 422, nil)
	select {
	case signed := <-commandsCh:
		payload, err := protocol.VerifyToken(signed, pub)
		if err != nil {
			t.Fatal("buyruq imzosi noto'g'ri:", err)
		}
		var c protocol.CommandPayload
		_ = json.Unmarshal(payload, &c)
		if c.DeviceID != dev.DeviceID || c.Cmd != protocol.CmdConfig || c.Args["log_level"] != "debug" {
			t.Fatalf("buyruq: %+v", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("buyruq agentga yetib kelmadi")
	}

	// --- kompyuter o'chirilmoqda: agent "shutdown" bilan yopadi -> offline
	mu.Lock()
	shutdown = true
	mu.Unlock()
	stopAgent()
	<-agentDone
	expectDashboard(t, dash, func(m map[string]any) bool {
		return m["type"] == "status" && m["device_id"] == dev.DeviceID && m["status"] == "offline" && m["reason"] == "shutdown"
	}, "offline (shutdown)")
	waitFor(t, "DB'da offline holat", func() bool {
		return e.count(`SELECT count(*) FROM devices WHERE id = $1 AND status = 'offline'`, dev.DeviceID) == 1
	})
	if n := e.count(`SELECT count(*) FROM status_events WHERE device_id = $1`, dev.DeviceID); n != 2 {
		t.Fatalf("status_events = %d, kutilgan 2 (online, offline)", n)
	}
}

// rawAgent — protokolni qo'lda bajaradigan minimal agent (chegaraviy holatlar uchun).
func (e *env) rawAgent(ctx context.Context, dev enrolled) *websocket.Conn {
	c, _, err := websocket.Dial(ctx, e.wsURL("/ws/agent"), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	data, _ := protocol.Encode(protocol.Auth{DeviceID: dev.DeviceID, Token: dev.DeviceToken})
	if err := c.Write(ctx, websocket.MessageText, data); err != nil {
		e.t.Fatal(err)
	}
	_, reply, err := c.Read(ctx)
	if err != nil {
		e.t.Fatal("auth_ok kelmadi:", err)
	}
	if m, _ := protocol.Decode(reply); m == nil || m.MessageType() != protocol.TypeAuthOK {
		e.t.Fatalf("auth_ok o'rniga: %s", reply)
	}
	return c
}

func TestConnectionEdgeCases(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dev := e.enroll("PC-02")

	// Noto'g'ri token -> 4401
	c, _, err := websocket.Dial(ctx, e.wsURL("/ws/agent"), nil)
	if err != nil {
		t.Fatal(err)
	}
	bad, _ := protocol.Encode(protocol.Auth{DeviceID: dev.DeviceID, Token: "wrong"})
	_ = c.Write(ctx, websocket.MessageText, bad)
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != protocol.CloseAuthFailed {
		t.Fatalf("noto'g'ri token: %v", err)
	}

	// Ikkinchi ulanish birinchisini 4409 bilan yopadi, holat online qoladi
	first := e.rawAgent(ctx, dev)
	waitFor(t, "online", func() bool { return e.redisStatus(dev.DeviceID) == "online" })
	second := e.rawAgent(ctx, dev)
	if _, _, err := first.Read(ctx); websocket.CloseStatus(err) != protocol.CloseReplaced {
		t.Fatalf("eski ulanish 4409 bilan yopilishi kerak edi: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if s := e.redisStatus(dev.DeviceID); s != "online" {
		t.Fatalf("almashtirishdan keyin holat %q (online bo'lishi kerak)", s)
	}

	// Kutilmagan uzilish (TCP uzildi) -> "aloqa yo'q"
	second.CloseNow()
	waitFor(t, "no_connection", func() bool { return e.redisStatus(dev.DeviceID) == "no_connection" })

	// Buzuq hodisa ack qilinadi (agent abadiy qayta yubormasin), DB'ga yozilmaydi
	third := e.rawAgent(ctx, dev)
	defer third.CloseNow()
	badUptime, _ := protocol.NewEvent(protocol.KindUptime, time.Now(), protocol.UptimePayload{Start: time.Now().Add(-time.Hour), End: time.Now()})
	data, _ := protocol.Encode(badUptime)
	_ = third.Write(ctx, websocket.MessageText, data)
	for {
		_, reply, err := third.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if m, _ := protocol.Decode(reply); m != nil && m.MessageType() == protocol.TypeAck {
			if ids := m.(protocol.Ack).EventIDs; len(ids) != 1 || ids[0] != badUptime.EventID {
				t.Fatalf("ack: %v", ids)
			}
			break
		}
	}
	if n := e.count(`SELECT count(*) FROM uptime_samples WHERE device_id = $1`, dev.DeviceID); n != 0 {
		t.Fatal("1 soatlik uptime bo'lagi yozilmasligi kerak edi")
	}
}

func TestUpdateAndUninstall(t *testing.T) {
	e := setup(t)
	dev := e.enroll("PC-03")

	// Update manifest: reliz yo'q -> 204; 100% rollout -> manifest
	platform := "windows-amd64"
	e.call("GET", "/api/agent/update-manifest?platform="+platform+"&channel=e2e"+e.suffix, dev.DeviceToken, nil, 204, nil)
	var rel struct {
		ID int `json:"id"`
	}
	e.call("POST", "/api/updates/releases", "", map[string]any{
		"version": "9.9.9", "platform": platform, "channel": "e2e" + e.suffix, "url": "https://example.uz/a.exe",
		"sha256": strings.Repeat("a", 64), "size_bytes": 100, "signature": "sig",
	}, 201, &rel)
	e.call("GET", "/api/agent/update-manifest?platform="+platform+"&channel=e2e"+e.suffix, dev.DeviceToken, nil, 204, nil) // 0%
	e.call("PUT", fmt.Sprintf("/api/updates/releases/%d/rollout", rel.ID), "", map[string]any{"rollout_percent": 100}, 200, nil)
	var manifest map[string]any
	e.call("GET", "/api/agent/update-manifest?platform="+platform+"&channel=e2e"+e.suffix, dev.DeviceToken, nil, 200, &manifest)
	if manifest["version"] != "9.9.9" || manifest["signature"] != "sig" {
		t.Fatalf("manifest: %v", manifest)
	}
	e.call("GET", "/api/agent/update-manifest?platform="+platform, "wrong-token", nil, 401, nil)

	// Uninstall: kod imzolangan, bir martalik
	var code struct {
		Code string `json:"code"`
	}
	e.call("POST", "/api/devices/"+dev.DeviceID+"/uninstall-code", "", nil, 200, &code)
	payload, err := protocol.VerifyToken(code.Code, e.pub)
	if err != nil {
		t.Fatal(err)
	}
	var u protocol.UninstallPayload
	_ = json.Unmarshal(payload, &u)
	if u.T != protocol.SignedUninstall || u.DeviceID != dev.DeviceID || u.Nonce == "" {
		t.Fatalf("uninstall kodi: %+v", u)
	}
	e.call("POST", "/api/agent/uninstall", dev.DeviceToken, map[string]string{"nonce": u.Nonce}, 200, nil)
	// Kompyuter o'chirildi: token endi ishlamaydi
	e.call("POST", "/api/agent/uninstall", dev.DeviceToken, map[string]string{"nonce": u.Nonce}, 401, nil)
	if n := e.count(`SELECT count(*) FROM devices WHERE id = $1 AND uninstalled_at IS NOT NULL`, dev.DeviceID); n != 1 {
		t.Fatal("uninstalled_at qo'yilmadi")
	}

	// RBAC: noto'g'ri enroll token, tokensiz so'rov
	e.call("GET", "/api/agent/regions", "nope", nil, 401, nil)
	saved := e.jwt
	e.jwt = ""
	e.call("GET", "/api/devices", "", nil, 401, nil)
	e.jwt = saved
}

// TestAnalytics — dinamik statistika: SQL haqiqiy sxemada ishlashi, doira (RBAC) va manbalarni birlashtirish.
func TestAnalytics(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	school := e.schoolID()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)

	// Ikki kompyuter: biri onlayn (8 GB RAM), biri o'chiq (RAM noma'lum)
	newDevice := func(host, status string) string {
		var id string
		err := e.pool.QueryRow(ctx, `INSERT INTO devices (school_id, district_id, region_id, hostname, os, status, token_hash)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', $3, $4 FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1
			RETURNING id`, school, host, status, host+e.suffix).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := newDevice("AN-1", "online"), newDevice("AN-2", "offline")
	e.exec(`INSERT INTO hardware_components (device_id, kind, model, capacity_bytes) VALUES ($1, 'ram', 'DDR4', 8589934592), ($1, 'cpu', 'Intel i3', NULL)`, a)
	if err := hwprofile.Backfill(ctx, e.pool, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil { // uskuna kesimlari profildan o'qiladi
		t.Fatal(err)
	}
	today := time.Now().In(api.Tashkent)
	at := time.Date(today.Year(), today.Month(), today.Day(), 9, 0, 0, 0, api.Tashkent)
	for i, dev := range []string{a, b} {
		for s := 0; s < 4+i*2; s++ { // a: 20 daqiqa, b: 30 daqiqa
			start := at.Add(time.Duration(s) * 5 * time.Minute)
			e.exec(`INSERT INTO uptime_samples (time, end_time, device_id, seconds, event_id) VALUES ($1, $2, $3, 300, gen_random_uuid())`, start, start.Add(5*time.Minute), dev)
		}
	}
	e.exec(`INSERT INTO app_usage (time, end_time, device_id, app_name, duration_sec, event_id) VALUES ($1, $2, $3, 'word.exe', 1800, gen_random_uuid())`, at, at.Add(30*time.Minute), a)
	e.exec(`INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, occurred_at)
		SELECT id, region_id, district_id, school_id, 'tamper', 'helper_killed', $2 FROM devices WHERE id = $1`, b, at)

	type result struct {
		Columns []map[string]any `json:"columns"`
		Rows    []struct {
			Dims   []map[string]string `json:"dims"`
			Values []*float64          `json:"values"`
		} `json:"rows"`
		Total int `json:"total"`
	}
	scope := fmt.Sprintf("/api/analytics/query?level=region&id=%d", regionID)
	day := today.Format("2006-01-02")

	// 1) Snapshot: RAM kesimi + ikki ko'rsatkich
	var r result
	e.call("POST", scope, "", map[string]any{"metrics": []string{"devices", "online"}, "dimensions": []string{"ram_size"}}, 200, &r)
	got := map[string][2]float64{}
	for _, row := range r.Rows {
		got[row.Dims[0]["label"]] = [2]float64{*row.Values[0], *row.Values[1]}
	}
	if got["8 GB"] != [2]float64{1, 1} || got["Noma'lum"] != [2]float64{1, 0} {
		t.Fatalf("RAM kesimi: %+v", got)
	}

	// 2) Turli manbalar bitta jadvalda: kompyuter bo'yicha emas, hudud bo'yicha (code meta bilan)
	e.call("POST", scope, "", map[string]any{
		"metrics": []string{"devices", "uptime_hours", "app_hours", "alerts"}, "dimensions": []string{"region"}, "from": day, "to": day,
	}, 200, &r)
	if len(r.Rows) != 1 || r.Rows[0].Dims[0]["meta"] != "r"+e.suffix {
		t.Fatalf("hudud kesimi: %+v", r.Rows)
	}
	v := r.Rows[0].Values
	if *v[0] != 2 || *v[1] != 0.8 || *v[2] != 0.5 || *v[3] != 1 { // 50 daqiqa = 0.8 soat, 30 daqiqa = 0.5
		t.Fatalf("qiymatlar: %v %v %v %v", *v[0], *v[1], *v[2], *v[3])
	}

	// 3) Kun soati bo'yicha faol kompyuterlar (xom uptime_samples) + filtr
	e.call("POST", scope, "", map[string]any{
		"metrics": []string{"active_devices"}, "dimensions": []string{"hour_of_day"}, "from": day, "to": day,
		"filters": map[string][]string{"status": {"online"}},
	}, 200, &r)
	if len(r.Rows) != 1 || r.Rows[0].Dims[0]["key"] != "9" || *r.Rows[0].Values[0] != 1 {
		t.Fatalf("soatlik: %+v", r.Rows)
	}

	// 4) Manbaga xos kesim va filtr qiymatlari
	e.call("POST", scope, "", map[string]any{"metrics": []string{"alerts"}, "dimensions": []string{"alert_category", "day"}, "from": day, "to": day}, 200, &r)
	if len(r.Rows) != 1 || r.Rows[0].Dims[0]["label"] != "Himoya buzilishi" || r.Rows[0].Dims[1]["key"] != day {
		t.Fatalf("ogohlantirish kesimi: %+v", r.Rows)
	}
	var vals struct {
		Items []map[string]string `json:"items"`
	}
	e.call("GET", fmt.Sprintf("/api/analytics/values?dim=cpu_model&level=region&id=%d", regionID), "", nil, 200, &vals)
	if len(vals.Items) != 2 {
		t.Fatalf("cpu qiymatlari: %+v", vals.Items)
	}
	// Katalogdagi har bir ko'rsatkich va har bir kesim SQL'i haqiqiy sxemada ishlashi kerak
	var cat struct {
		Sources []struct {
			ID       string `json:"id"`
			Snapshot bool   `json:"snapshot"`
			Hourly   bool   `json:"hourly"`
		} `json:"sources"`
		Metrics []struct {
			ID     string `json:"id"`
			Source string `json:"source"`
		} `json:"metrics"`
		Dimensions []struct {
			ID      string   `json:"id"`
			Time    bool     `json:"time"`
			Hour    bool     `json:"hour"`
			Sources []string `json:"sources"`
		} `json:"dimensions"`
	}
	e.call("GET", "/api/analytics/catalog", "", nil, 200, &cat)
	first := map[string]string{}
	for _, m := range cat.Metrics {
		e.call("POST", scope, "", map[string]any{"metrics": []string{m.ID}, "from": day, "to": day}, 200, nil)
		if first[m.Source] == "" {
			first[m.Source] = m.ID
		}
	}
	checked := 0
	for _, d := range cat.Dimensions {
		for _, src := range cat.Sources {
			if (d.Time && src.Snapshot) || (d.Hour && !src.Hourly) || (len(d.Sources) > 0 && !slices.Contains(d.Sources, src.ID)) {
				continue
			}
			req := map[string]any{"metrics": []string{first[src.ID]}, "dimensions": []string{d.ID}, "from": day, "to": day}
			if !d.Time {
				req["filters"] = map[string][]string{d.ID: {"x"}}
			}
			e.call("POST", scope, "", req, 200, nil)
			checked++
		}
	}
	if checked < len(cat.Dimensions) {
		t.Fatalf("faqat %d kombinatsiya tekshirildi", checked)
	}

	// 5) Xato so'rovlar — 422, SQL ishga tushmaydi
	e.call("POST", scope, "", map[string]any{"metrics": []string{"devices"}, "dimensions": []string{"day"}}, 422, nil)
	e.call("POST", scope, "", map[string]any{"metrics": []string{"1; DROP TABLE devices"}}, 422, nil)

	// 6) RBAC: boshqa viloyat foydalanuvchisi bu hududni ko'rmaydi, o'z doirasida esa 0 kompyuter
	e.exec(`INSERT INTO regions (code, name) VALUES ($1, 'Boshqa viloyat')`, "o"+e.suffix)
	hash, _ := auth.HashPassword("region-password-1")
	e.exec(`INSERT INTO users (username, password_hash, role, role_id, region_id) SELECT $1, $2, 'region', (SELECT id FROM roles WHERE code = 'region'), id FROM regions WHERE code = $3`, "reg"+e.suffix, hash, "o"+e.suffix)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	e.call("POST", "/api/auth/login", "", map[string]string{"username": "reg" + e.suffix, "password": "region-password-1"}, 200, &login)
	e.call("POST", scope, login.AccessToken, map[string]any{"metrics": []string{"devices"}}, 403, nil)
	e.call("POST", "/api/analytics/query", login.AccessToken, map[string]any{"metrics": []string{"devices"}}, 200, &r)
	if len(r.Rows) != 1 || *r.Rows[0].Values[0] != 0 {
		t.Fatalf("boshqa viloyat doirasi: %+v", r.Rows)
	}
}

// Xarita API'lari: tumanlar, maktablar (koordinata + holat), kompyuterlar, joylashuvni belgilash va RBAC.
func TestGeo(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	school := e.schoolID()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	scope := fmt.Sprintf("level=region&id=%d", regionID)
	for i, status := range []string{"online", "no_connection", "offline"} {
		e.exec(`INSERT INTO devices (school_id, district_id, region_id, hostname, os, status, token_hash)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', $3, $4 FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1`,
			school, fmt.Sprintf("GEO-%d", i), status, fmt.Sprintf("geo-%d-%s", i, e.suffix))
	}

	var districts struct {
		Items []struct {
			Name       string `json:"name"`
			RegionCode string `json:"region_code"`
			Schools    int    `json:"schools"`
			Located    int    `json:"located"`
		} `json:"items"`
	}
	e.call("GET", "/api/geo/districts?"+scope, "", nil, 200, &districts)
	if len(districts.Items) != 1 || districts.Items[0].Schools != 1 || districts.Items[0].Located != 0 || districts.Items[0].RegionCode != "r"+e.suffix {
		t.Fatalf("tumanlar: %+v", districts.Items)
	}

	type schoolsResp struct {
		Items []struct {
			ID           int32    `json:"id"`
			Latitude     *float64 `json:"latitude"`
			Devices      int      `json:"devices"`
			Online       int      `json:"online"`
			NoConnection int      `json:"no_connection"`
			Offline      int      `json:"offline"`
		} `json:"items"`
	}
	var sr schoolsResp
	e.call("GET", "/api/geo/schools?"+scope, "", nil, 200, &sr)
	if len(sr.Items) != 1 || sr.Items[0].Latitude != nil || sr.Items[0].Devices != 3 || sr.Items[0].Online != 1 || sr.Items[0].NoConnection != 1 || sr.Items[0].Offline != 1 {
		t.Fatalf("maktablar: %+v", sr.Items)
	}

	// Joylashuv: noto'g'ri qiymatlar rad etiladi, to'g'risi saqlanadi, null bilan o'chiriladi
	loc := fmt.Sprintf("/api/geo/schools/%d/location", school)
	e.call("PUT", loc, "", map[string]any{"latitude": 69.24, "longitude": 41.31}, 422, nil) // almashib qolgan
	e.call("PUT", loc, "", map[string]any{"latitude": 41.31}, 422, nil)
	e.call("PUT", loc, "", map[string]any{"latitude": 41.311081, "longitude": 69.240562}, 200, nil)
	e.call("GET", "/api/geo/schools?"+scope, "", nil, 200, &sr)
	if sr.Items[0].Latitude == nil || *sr.Items[0].Latitude != 41.311081 {
		t.Fatalf("koordinata saqlanmadi: %+v", sr.Items[0])
	}
	e.call("PUT", "/api/geo/schools/999999999/location", "", map[string]any{"latitude": nil, "longitude": nil}, 404, nil)

	var devs struct {
		Items []struct {
			Hostname string `json:"hostname"`
			Status   string `json:"status"`
		} `json:"items"`
	}
	e.call("GET", fmt.Sprintf("/api/geo/devices?school=%d,%d", school, school), "", nil, 200, &devs)
	if len(devs.Items) != 3 || devs.Items[0].Hostname != "GEO-0" || devs.Items[0].Status != "online" {
		t.Fatalf("kompyuterlar: %+v", devs.Items)
	}
	e.call("GET", "/api/geo/devices?school=abc", "", nil, 422, nil)

	// RBAC: boshqa viloyat foydalanuvchisi bu maktabni ko'rmaydi va o'zgartira olmaydi
	e.exec(`INSERT INTO regions (code, name) VALUES ($1, 'Boshqa viloyat')`, "g"+e.suffix)
	hash, _ := auth.HashPassword("region-password-1")
	e.exec(`INSERT INTO users (username, password_hash, role, role_id, region_id) SELECT $1, $2, 'region', (SELECT id FROM roles WHERE code = 'region'), id FROM regions WHERE code = $3`, "geo"+e.suffix, hash, "g"+e.suffix)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	e.call("POST", "/api/auth/login", "", map[string]string{"username": "geo" + e.suffix, "password": "region-password-1"}, 200, &login)
	e.call("GET", "/api/geo/schools?"+scope, login.AccessToken, nil, 403, nil)
	e.call("PUT", loc, login.AccessToken, map[string]any{"latitude": 41.0, "longitude": 69.0}, 403, nil)
	e.call("GET", fmt.Sprintf("/api/geo/devices?school=%d", school), login.AccessToken, nil, 200, &devs)
	if len(devs.Items) != 0 {
		t.Fatalf("boshqa viloyat kompyuterlarni ko'rdi: %+v", devs.Items)
	}
	e.call("GET", "/api/geo/schools", login.AccessToken, nil, 200, &sr)
	if len(sr.Items) != 0 {
		t.Fatalf("boshqa viloyat doirasi: %+v", sr.Items)
	}
}

// TestOrg — tuzilma CRUD: huquqlar, takroriy kod, ko'chirish (kompyuterlar ham), ichi bo'sh bo'lmaganini o'chirmaslik.
func TestOrg(t *testing.T) {
	e := setup(t)
	type created struct {
		ID int32 `json:"id"`
	}
	type children struct {
		Level     *string `json:"level"`
		CanManage bool    `json:"can_manage"`
		Items     []struct {
			ID       int32    `json:"id"`
			Code     string   `json:"code"`
			Name     string   `json:"name"`
			Latitude *float64 `json:"latitude"`
			Children int      `json:"children"`
			Devices  int      `json:"devices"`
		} `json:"items"`
	}

	// --- viloyat (respublika admini)
	var reg created
	e.call("POST", "/api/org/regions", "", map[string]any{"code": "Bad Code", "name": "X viloyati"}, 422, nil)
	e.call("POST", "/api/org/regions", "", map[string]any{"code": "o" + e.suffix, "name": "  Yangi   viloyat "}, 201, &reg)
	e.call("POST", "/api/org/regions", "", map[string]any{"code": "o" + e.suffix, "name": "Takror"}, 409, nil)
	e.call("PUT", fmt.Sprintf("/api/org/regions/%d", reg.ID), "", map[string]any{"code": "o" + e.suffix, "name": "Yangi viloyati"}, 200, nil)
	if n := e.count(`SELECT count(*) FROM regions WHERE id = $1 AND name = 'Yangi viloyati'`, reg.ID); n != 1 {
		t.Fatal("viloyat nomi yangilanmadi")
	}

	// --- tuman va maktab
	var dist, school created
	e.call("POST", "/api/org/districts", "", map[string]any{"region_id": reg.ID, "code": "1703202", "name": "Asaka tumani"}, 201, &dist)
	e.call("POST", "/api/org/districts", "", map[string]any{"region_id": reg.ID, "code": "1703202", "name": "Takror"}, 409, nil)
	e.call("POST", "/api/org/districts", "", map[string]any{"region_id": 32000, "code": "x1", "name": "Yo'q viloyat"}, 422, nil)
	e.call("POST", "/api/org/schools", "", map[string]any{"district_id": dist.ID, "code": "AS-001", "name": "1-son maktab", "latitude": 40.64, "longitude": 72.24}, 201, &school)
	e.call("POST", "/api/org/schools", "", map[string]any{"district_id": dist.ID, "code": "AS-002", "name": "2-son maktab", "latitude": 72.24, "longitude": 40.64}, 422, nil)

	var ch children
	e.call("GET", fmt.Sprintf("/api/org/children?level=district&id=%d", dist.ID), "", nil, 200, &ch)
	if !ch.CanManage || len(ch.Items) != 1 || ch.Items[0].Code != "AS-001" || ch.Items[0].Latitude == nil {
		t.Fatalf("tuman maktablari: %+v", ch)
	}
	e.call("GET", fmt.Sprintf("/api/org/children?level=region&id=%d", reg.ID), "", nil, 200, &ch)
	if len(ch.Items) != 1 || ch.Items[0].Children != 1 {
		t.Fatalf("viloyat tumanlari: %+v", ch)
	}

	// --- huquqlar: viloyat admini o'z viloyatida ishlaydi, boshqasida — yo'q
	login := func(user, role, col string, id int32) string {
		hash, _ := auth.HashPassword("org-password-123")
		e.exec(fmt.Sprintf(`INSERT INTO users (username, password_hash, role, role_id, %s) VALUES ($1, $2, $3::user_role, (SELECT id FROM roles WHERE code = $3::text), $4)`, col), user+e.suffix, hash, role, id)
		var l struct {
			AccessToken string `json:"access_token"`
		}
		e.call("POST", "/api/auth/login", "", map[string]string{"username": user + e.suffix, "password": "org-password-123"}, 200, &l)
		return l.AccessToken
	}
	var testRegion int32
	_ = e.pool.QueryRow(context.Background(), `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&testRegion)
	regTok := login("oreg", "region", "region_id", reg.ID)
	e.call("POST", "/api/org/regions", regTok, map[string]any{"code": "z" + e.suffix, "name": "Ruxsatsiz"}, 403, nil)
	e.call("POST", "/api/org/districts", regTok, map[string]any{"region_id": testRegion, "code": "z1", "name": "Begona"}, 403, nil)
	e.call("POST", "/api/org/schools", regTok, map[string]any{"district_id": dist.ID, "code": "AS-003", "name": "3-son maktab"}, 201, nil)
	e.call("PUT", fmt.Sprintf("/api/org/districts/%d", dist.ID), regTok, map[string]any{"code": "1703202", "name": "Asaka tumani", "region_id": testRegion}, 403, nil)

	distTok := login("odist", "district", "district_id", dist.ID)
	e.call("POST", "/api/org/schools", distTok, map[string]any{"district_id": dist.ID, "code": "AS-004", "name": "4-son maktab"}, 201, nil)
	e.call("POST", "/api/org/districts", distTok, map[string]any{"region_id": reg.ID, "code": "z2", "name": "Ruxsatsiz"}, 403, nil)
	e.call("GET", fmt.Sprintf("/api/org/children?level=region&id=%d", reg.ID), distTok, nil, 403, nil)
	e.call("GET", fmt.Sprintf("/api/org/children?level=district&id=%d", dist.ID), distTok, nil, 200, &ch)
	if !ch.CanManage || len(ch.Items) != 3 {
		t.Fatalf("tuman admini ro'yxati: %+v", ch)
	}

	// --- ko'chirish: test maktabi (kompyuteri bilan) yangi tumanga — kompyuter yo'li ham yangilanadi
	old := e.schoolID()
	e.exec(`INSERT INTO devices (school_id, district_id, region_id, hostname, os, token_hash)
		SELECT s.id, s.district_id, d.region_id, 'ORG-1', 'windows', $2 FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1`, old, "org-"+e.suffix)
	var moved struct {
		Moved int `json:"moved_devices"`
	}
	e.call("PUT", fmt.Sprintf("/api/org/schools/%d", old), "", map[string]any{"code": "s1", "name": "Test maktab", "district_id": dist.ID}, 200, &moved)
	if moved.Moved != 1 || e.count(`SELECT count(*) FROM devices WHERE school_id = $1 AND district_id = $2 AND region_id = $3`, old, dist.ID, reg.ID) != 1 {
		t.Fatalf("kompyuter yangi tumanga o'tmadi: %+v", moved)
	}
	e.call("PUT", "/api/org/schools/999999999", "", map[string]any{"code": "s1", "name": "Yo'q"}, 404, nil)

	// --- o'chirish: ichida narsa bo'lsa — 409, bo'sh bo'lsa — 200
	e.call("DELETE", fmt.Sprintf("/api/org/schools/%d", old), "", nil, 409, nil)            // kompyuter bor
	e.call("DELETE", fmt.Sprintf("/api/org/districts/%d", dist.ID), "", nil, 409, nil)      // maktablar bor
	e.call("DELETE", fmt.Sprintf("/api/org/regions/%d", reg.ID), "", nil, 409, nil)         // tuman bor
	e.call("DELETE", fmt.Sprintf("/api/org/schools/%d", school.ID), distTok, nil, 200, nil) // bo'sh maktab
	e.call("DELETE", fmt.Sprintf("/api/org/regions/%d", reg.ID), regTok, nil, 403, nil)     // faqat respublika
	if e.count(`SELECT count(*) FROM schools WHERE id = $1`, school.ID) != 0 {
		t.Fatal("maktab o'chmadi")
	}
}

// TestDeviceFilters — uskuna profili (enrollment va inventar) hamda Kompyuterlar sahifasi filtrlari.
func TestDeviceFilters(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)

	enroll := func(host string, caps []string, hw []protocol.HardwareComponent) string {
		var out enrolled
		e.call("POST", "/api/agent/enroll", "enroll", map[string]any{
			"school_id": e.schoolID(), "hostname": host, "os": "windows", "os_version": "Windows 11 Pro 24H2 (build 26100)",
			"agent_version": "1.1.0", "hardware": hw, "hardware_caps": caps,
		}, 200, &out)
		return out.DeviceID
	}
	// Yangi agent: RAM/disk turi va kamera bilan
	intel := enroll("HW-INTEL", protocol.HardwareCaps, []protocol.HardwareComponent{
		{Kind: protocol.HWCPU, Model: "Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz", Vendor: "GenuineIntel"},
		{Kind: protocol.HWGPU, Model: "Intel(R) UHD Graphics 630", Vendor: "Intel Corporation"},
		{Kind: protocol.HWRAM, Serial: "R1", Slot: "DIMM0", CapacityBytes: 4 << 30, Type: "DDR4"},
		{Kind: protocol.HWRAM, Serial: "R2", Slot: "DIMM1", CapacityBytes: 4 << 30, Type: "DDR4"},
		{Kind: protocol.HWDisk, Serial: "D1", Model: "KINGSTON SA400S37240G", CapacityBytes: 240_057_409_536, Type: protocol.DiskSSD},
		{Kind: protocol.HWCamera, Model: "HD Webcam", Slot: `USB\VID_0C45`},
	})
	// Eski agent: turlar va kamera tekshiruvi yo'q
	amd := enroll("HW-AMD", nil, []protocol.HardwareComponent{
		{Kind: protocol.HWCPU, Model: "AMD Ryzen 5 3600 6-Core Processor", Vendor: "AuthenticAMD"},
		{Kind: protocol.HWGPU, Model: "Radeon RX 580 Series", Vendor: "Advanced Micro Devices, Inc."},
		{Kind: protocol.HWRAM, Serial: "R3", Slot: "DIMM0", CapacityBytes: 16 << 30},
		{Kind: protocol.HWDisk, Serial: "D2", Model: "ST1000DM010", CapacityBytes: 1_000_204_886_016},
	})

	type profile struct {
		vendor, gen, gpuType, ramType, diskType string
		ram, disk                               *int32
		camera                                  *bool
	}
	read := func(id string) profile {
		var p profile
		err := e.pool.QueryRow(ctx, `SELECT cpu_vendor, cpu_gen, gpu_type, ram_type, disk_type, ram_gb, disk_gb, has_camera
			FROM device_hw_profile WHERE device_id = $1`, id).Scan(&p.vendor, &p.gen, &p.gpuType, &p.ramType, &p.diskType, &p.ram, &p.disk, &p.camera)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := read(intel)
	if p.vendor != "Intel" || p.gen != "Intel Core 8-avlod" || p.gpuType != "integrated" || p.ramType != "DDR4" ||
		p.diskType != "SSD" || *p.ram != 8 || *p.disk != 240 || p.camera == nil || !*p.camera {
		t.Fatalf("Intel profili: %+v", p)
	}
	p = read(amd)
	if p.vendor != "AMD" || p.gen != "AMD Ryzen 3000" || p.gpuType != "discrete" || p.ramType != "" || *p.ram != 16 || p.camera != nil {
		t.Fatalf("AMD profili (eski agent: kamera noma'lum): %+v", p)
	}

	// Agent yangilandi: o'sha komponentlar, endi turlari bilan — tur yoziladi, profil qayta hisoblanadi
	_, err := ingest.SaveHardware(ctx, e.pool, mustUUID(t, amd), []protocol.HardwareComponent{
		{Kind: protocol.HWCPU, Model: "AMD Ryzen 5 3600 6-Core Processor", Vendor: "AuthenticAMD"},
		{Kind: protocol.HWGPU, Model: "Radeon RX 580 Series", Vendor: "Advanced Micro Devices, Inc."},
		{Kind: protocol.HWRAM, Serial: "R3", Slot: "DIMM0", CapacityBytes: 16 << 30, Type: "DDR4"},
		{Kind: protocol.HWDisk, Serial: "D2", Model: "ST1000DM010", CapacityBytes: 1_000_204_886_016, Type: protocol.DiskHDD},
	}, time.Now(), protocol.HardwareCaps)
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM hardware_components WHERE device_id = $1`, amd); n != 4 {
		t.Fatalf("tur o'zgarishi yangi komponent yaratmasligi kerak: %d", n)
	}
	p = read(amd)
	if p.ramType != "DDR4" || p.diskType != "HDD" || *p.disk != 1000 || p.camera == nil || *p.camera {
		t.Fatalf("yangilangan AMD profili: %+v", p)
	}

	// --- ro'yxat: bitta bo'lim ichida YOKI, bo'limlar orasida VA
	scope := fmt.Sprintf("level=region&id=%d", regionID)
	type page struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	list := func(filter string) page {
		var pg page
		e.call("GET", "/api/devices?"+scope+"&"+filter, "", nil, 200, &pg)
		return pg
	}
	cases := map[string]int{
		"cpu_vendor=Intel":                      1,
		"cpu_vendor=Intel&cpu_vendor=AMD":       2,
		"cpu_vendor=AMD&ram_type=DDR4":          1,
		"cpu_vendor=Intel&disk_type=HDD":        0,
		"camera=yes":                            1,
		"camera=no":                             1,
		"ram_size=8&disk_size=240":              1,
		"gpu_type=discrete":                     1,
		"os_name=Windows+11":                    2,
		"cpu_gen=Intel+Core+8-avlod&q=hw-intel": 1,
		"q=HW_":                                 0, // "_" — oddiy belgi, LIKE shabloni emas
	}
	for f, want := range cases {
		if got := list(f).Total; got != want {
			t.Errorf("%s: %d ta, kutilgan %d", f, got, want)
		}
	}
	row := list("cpu_vendor=Intel").Items[0]
	if row["hostname"] != "HW-INTEL" || row["cpu_model"] != "Core i5-8400" || row["ram_gb"] != float64(8) || row["has_camera"] != true || row["school_name"] != "Test maktab" {
		t.Fatalf("ro'yxat qatori: %v", row)
	}
	e.call("GET", "/api/devices?"+scope+"&sort=nope", "", nil, 422, nil)

	// --- xarita: maktab nuqtalari (joylashuvi yo'q maktab — alohida sanaladi)
	var pts struct {
		Items     []map[string]any `json:"items"`
		Located   int              `json:"located"`
		Unlocated int              `json:"unlocated"`
	}
	e.call("GET", "/api/devices/points?"+scope+"&cpu_vendor=Intel", "", nil, 200, &pts)
	if len(pts.Items) != 0 || pts.Unlocated != 1 {
		t.Fatalf("joylashuvsiz maktab: %+v", pts)
	}
	e.exec(`UPDATE schools SET latitude = 41.3, longitude = 69.25 WHERE id = $1`, e.schoolID())
	e.call("GET", "/api/devices/points?"+scope, "", nil, 200, &pts)
	if len(pts.Items) != 1 || pts.Located != 2 || pts.Items[0]["total"] != float64(2) || pts.Items[0]["lat"] != 41.3 {
		t.Fatalf("xarita nuqtalari: %+v", pts)
	}

	// --- fasetlar: bo'lim o'z tanlovisiz sanaladi (AMD ham ko'rinadi), qolgan bo'limlar — tanlov bilan
	var fc struct {
		Facets []struct {
			ID     string `json:"id"`
			Values []struct {
				Key   string `json:"key"`
				Label string `json:"label"`
				Count int    `json:"count"`
			} `json:"values"`
		} `json:"facets"`
	}
	e.call("GET", "/api/devices/facets?"+scope+"&cpu_vendor=Intel", "", nil, 200, &fc)
	got := map[string]map[string]int{}
	labels := map[string]string{}
	for _, f := range fc.Facets {
		got[f.ID] = map[string]int{}
		for _, v := range f.Values {
			got[f.ID][v.Key] = v.Count
			labels[f.ID+"="+v.Key] = v.Label
		}
	}
	if got["cpu_vendor"]["Intel"] != 1 || got["cpu_vendor"]["AMD"] != 1 {
		t.Errorf("cpu_vendor fasetida ikkala qiymat ham bo'lishi kerak: %v", got["cpu_vendor"])
	}
	if len(got["ram_type"]) != 1 || got["ram_type"]["DDR4"] != 1 || got["disk_type"]["HDD"] != 0 {
		t.Errorf("boshqa fasetlar Intel filtri bilan: ram_type=%v disk_type=%v", got["ram_type"], got["disk_type"])
	}
	if labels["camera=yes"] != "Bor" || labels["disk_size=240"] != "240 GB" || labels["gpu_type=integrated"] != "Integratsiyalashgan" {
		t.Errorf("faset nomlari: %v", labels)
	}
	e.call("GET", "/api/devices/facets?"+scope+"&cpu_vendor=AMD", "", nil, 200, &fc)
	for _, f := range fc.Facets {
		for _, v := range f.Values {
			if f.ID == "disk_size" && v.Key == "1000" && v.Label != "1 TB" {
				t.Errorf("1000 GB disk nomi: %q", v.Label)
			}
		}
	}
}

func mustUUID(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatal(err)
	}
	return u
}

// TestOverview — Umumiy panel: qamrov, agent salomatligi, maktablar holati va hodisalar lentasi.
func TestOverview(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	scope := fmt.Sprintf("level=region&id=%d", regionID)
	s1 := e.schoolID()
	// Ikkinchi maktab (kompyutersiz) va ikkinchi tuman (bo'sh) — qamrovda "jami"ga kiradi, "qamrab olingan"ga emas
	e.exec(`INSERT INTO schools (district_id, code, name) SELECT district_id, 's2', 'Bo''sh maktab' FROM schools WHERE id = $1`, s1)
	e.exec(`INSERT INTO districts (region_id, code, name) VALUES ($1, 'd2', 'Bo''sh tuman')`, regionID)

	newDevice := func(host, status, version string) string {
		var id string
		err := e.pool.QueryRow(ctx, `INSERT INTO devices (school_id, district_id, region_id, hostname, os, status, agent_version, token_hash, last_seen_at)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', $3, $4, $5, now() FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1
			RETURNING id`, s1, host, status, version, host+e.suffix).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	on := newDevice("OV-1", "online", "99.0.0")
	nc := newDevice("OV-2", "no_connection", "1.0.0")
	newDevice("OV-3", "offline", "1.0.0")
	platform := "test-" + e.suffix
	e.exec(`INSERT INTO agent_releases (version, platform, url, sha256, size_bytes, signature, rollout_percent) VALUES ('99.0.0', $1, 'x', 'x', 1, 'x', 10)`, platform)
	t.Cleanup(func() { e.exec(`DELETE FROM agent_releases WHERE platform = $1`, platform) })

	var ov struct {
		AliveTTL int `json:"alive_ttl_seconds"`
		Coverage map[string]int
		Agents   struct {
			Latest   string `json:"latest"`
			OnLatest int    `json:"on_latest"`
			Total    int    `json:"total"`
		}
	}
	e.call("GET", "/api/stats/overview?"+scope, "", nil, 200, &ov)
	want := map[string]int{"regions": 1, "regions_covered": 1, "districts": 2, "districts_covered": 1, "schools": 2, "schools_covered": 1}
	for k, v := range want {
		if ov.Coverage[k] != v {
			t.Errorf("qamrov %s = %d, kutilgan %d", k, ov.Coverage[k], v)
		}
	}
	if ov.AliveTTL != 90 || ov.Agents.Total != 3 || ov.Agents.OnLatest != 1 || ov.Agents.Latest == "" {
		t.Errorf("overview: %+v", ov)
	}

	// --- maktablar: problem — aloqasiz kompyuteri bor; offline — birorta onlayn yo'q
	var sch struct {
		Items  []map[string]any `json:"items"`
		Counts map[string]int   `json:"counts"`
	}
	e.call("GET", "/api/stats/schools?"+scope+"&filter=problem", "", nil, 200, &sch)
	if len(sch.Items) != 1 || sch.Items[0]["no_connection"] != float64(1) || sch.Counts["all"] != 1 || sch.Counts["problem"] != 1 || sch.Counts["offline"] != 0 {
		t.Fatalf("maktablar: %+v", sch)
	}
	e.call("GET", "/api/stats/schools?"+scope+"&filter=offline", "", nil, 200, &sch)
	if len(sch.Items) != 0 {
		t.Fatalf("oflayn maktab bo'lmasligi kerak: %+v", sch.Items)
	}
	e.call("GET", "/api/stats/schools?"+scope+"&filter=nope", "", nil, 422, nil)

	// --- hodisalar: uch manba bitta lentada, yangisidan; daraja va tur filtri
	now := time.Now()
	e.exec(`INSERT INTO status_events (time, device_id, status, reason) VALUES ($1, $2, 'online', 'connect'), ($3, $4, 'no_connection', 'timeout')`,
		now.Add(-3*time.Minute), on, now.Add(-2*time.Minute), nc)
	e.exec(`INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, occurred_at)
		SELECT id, region_id, district_id, school_id, 'tamper', 'helper_killed', $2 FROM devices WHERE id = $1`, nc, now.Add(-time.Minute))
	e.exec(`INSERT INTO agent_logs (time, device_id, level, message, event_id) VALUES ($1, $2, 'ERROR', 'disk to''ldi', gen_random_uuid())`, now.Add(-30*time.Second), on)
	type evs struct {
		Items []struct {
			T string `json:"type"`
			L string `json:"level"`
			K string `json:"kind"`
			H string `json:"hostname"`
			S string `json:"school_name"`
		} `json:"items"`
	}
	var ev evs
	e.call("GET", "/api/events?"+scope+"&limit=10", "", nil, 200, &ev)
	got := []string{}
	for _, it := range ev.Items {
		got = append(got, it.T+":"+it.L+":"+it.K+":"+it.H)
	}
	wantEv := []string{"log:error:ERROR:OV-1", "alert:error:helper_killed:OV-2", "status:warn:no_connection:OV-2", "status:info:online:OV-1"}
	if strings.Join(got, ",") != strings.Join(wantEv, ",") || ev.Items[0].S != "Test maktab" {
		t.Fatalf("hodisalar:\n got %v\nwant %v", got, wantEv)
	}
	e.call("GET", "/api/events?"+scope+"&severity=warn&type=status&type=alert", "", nil, 200, &ev)
	if len(ev.Items) != 1 || ev.Items[0].K != "no_connection" {
		t.Fatalf("filtrlangan hodisalar: %+v", ev.Items)
	}
	e.call("GET", "/api/events?"+scope+"&limit=2", "", nil, 200, &ev)
	if len(ev.Items) != 2 {
		t.Fatalf("limit: %d", len(ev.Items))
	}
	e.call("GET", "/api/events?type=nope", "", nil, 422, nil)
}

// TestCommandCenter — Boshqaruv markazi: bola tugunlar, xavfsizlik tekshiruvlari, ochiq ogohlantirishlar va xulosalar.
func TestCommandCenter(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	s1 := e.schoolID()
	e.exec(`INSERT INTO schools (district_id, code, name) SELECT district_id, 's2', 'Bo''sh maktab' FROM schools WHERE id = $1`, s1)
	e.exec(`INSERT INTO districts (region_id, code, name) VALUES ($1, 'd2', 'Bo''sh tuman')`, regionID)

	newDevice := func(host, status, osVersion string) string {
		var id string
		err := e.pool.QueryRow(ctx, `INSERT INTO devices (school_id, district_id, region_id, hostname, os, os_version, status, token_hash, last_seen_at)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', $3, $4, $5, now() FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1
			RETURNING id`, s1, host, osVersion, status, host+e.suffix).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	newDevice("CC-1", "online", "Windows 7 Professional 6.1")
	nc := newDevice("CC-2", "no_connection", "Windows 10 Pro 22H2")
	newDevice("CC-3", "offline", "Windows 11 Pro 24H2")
	// Windows 10 "Windows 1..." deb Windows 7/8 ga adashmasligi kerak; tamper ogohlantirishi hal qilinmagan
	e.exec(`INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, occurred_at)
		SELECT id, region_id, district_id, school_id, 'tamper', 'helper_killed', now() FROM devices WHERE id = $1`, nc)

	type node struct {
		ID           int    `json:"id"`
		Name         string `json:"name"`
		Schools      int    `json:"schools"`
		Covered      int    `json:"schools_covered"`
		Total        int    `json:"total"`
		Online       int    `json:"online"`
		NoConnection int    `json:"no_connection"`
		Offline      int    `json:"offline"`
		OpenAlerts   int    `json:"open_alerts"`
		Alerts7d     int    `json:"alerts_7d"`
	}
	var res struct {
		ChildLevel string `json:"child_level"`
		Totals     node   `json:"totals"`
		Children   []node `json:"children"`
		Insights   []struct{ Tone, Title, Text string }
		Security   struct {
			Score  *int `json:"score"`
			Checks []struct {
				Key       string
				OK, Total int
			}
		}
		OpenAlerts []struct {
			Category, Kind string
			Alerts         int
		} `json:"open_alerts"`
	}
	e.call("GET", fmt.Sprintf("/api/stats/command?level=region&id=%d", regionID), "", nil, 200, &res)

	tt := res.Totals
	if res.ChildLevel != "district" || tt.Total != 3 || tt.Online != 1 || tt.NoConnection != 1 || tt.Offline != 1 || tt.Schools != 2 || tt.Covered != 1 || tt.OpenAlerts != 1 || tt.Alerts7d != 1 {
		t.Fatalf("jami: %+v (%s)", tt, res.ChildLevel)
	}
	if len(res.Children) != 2 {
		t.Fatalf("2 ta tuman kutilgan (bo'shi ham): %+v", res.Children)
	}
	for _, c := range res.Children {
		if c.Name == "Bo'sh tuman" && (c.Total != 0 || c.Schools != 0) {
			t.Errorf("bo'sh tuman: %+v", c)
		}
		if c.Name != "Bo'sh tuman" && (c.Total != 3 || c.Schools != 2) {
			t.Errorf("tuman: %+v", c)
		}
	}
	checks := map[string][2]int{}
	for _, c := range res.Security.Checks {
		checks[c.Key] = [2]int{c.OK, c.Total}
	}
	if checks["os"] != [2]int{2, 3} || checks["tamper"] != [2]int{2, 3} || checks["hardware"] != [2]int{3, 3} || checks["seen"] != [2]int{3, 3} {
		t.Errorf("tekshiruvlar: %+v", checks)
	}
	if res.Security.Score == nil {
		t.Error("indeks bo'lishi kerak")
	}
	if len(res.OpenAlerts) != 1 || res.OpenAlerts[0].Kind != "helper_killed" || res.OpenAlerts[0].Alerts != 1 {
		t.Errorf("ochiq ogohlantirishlar: %+v", res.OpenAlerts)
	}
	titles := map[string]bool{}
	for _, in := range res.Insights {
		titles[in.Title] = true
	}
	if !titles["Agent himoyasi buzilgan"] || !titles["Eskirgan operatsion tizim"] || !titles["Faollik past"] {
		t.Errorf("xulosalar: %+v", res.Insights)
	}

	// Maktab darajasi: bola yo'q, jami baribir hisoblanadi
	e.call("GET", fmt.Sprintf("/api/stats/command?level=school&id=%d", s1), "", nil, 200, &res)
	if res.ChildLevel != "" || len(res.Children) != 0 || res.Totals.Total != 3 || res.Totals.Schools != 1 {
		t.Errorf("maktab darajasi: %+v", res)
	}
}

// TestLogsAndAlerts — Loglar (bitta manbali so'rov, qidiruv, statistika) va Xavflar (daraja, filtrlar,
// kursor bilan sahifalash, hal qilish, xulosa).
func TestLogsAndAlerts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	scope := fmt.Sprintf("level=region&id=%d", regionID)
	s1 := e.schoolID()
	newDevice := func(host string) string {
		var id string
		err := e.pool.QueryRow(ctx, `INSERT INTO devices (school_id, district_id, region_id, hostname, os, status, token_hash, last_seen_at)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', 'online', $3, now() FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1
			RETURNING id`, s1, host, host+e.suffix).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	d1, d2 := newDevice("LG-1"), newDevice("LG-2")
	now := time.Now()
	e.exec(`INSERT INTO status_events (time, device_id, status, reason) VALUES ($1, $2, 'online', 'connect'), ($3, $2, 'no_connection', 'timeout')`,
		now.Add(-50*time.Minute), d1, now.Add(-20*time.Second))
	e.exec(`INSERT INTO agent_logs (time, device_id, level, message, event_id) VALUES ($1, $2, 'ERROR', 'disk to''ldi', gen_random_uuid())`, now.Add(-10*time.Minute), d2)
	addAlert := func(dev, category, kind string, ago time.Duration, details string) {
		e.exec(`INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, details, occurred_at)
			SELECT id, region_id, district_id, school_id, $2, $3, $4::jsonb, $5 FROM devices WHERE id = $1`, dev, category, kind, details, now.Add(-ago))
	}
	addAlert(d1, "tamper", "binary_missing", 5*time.Minute, `{"what":"binary_missing"}`)                       // critical
	addAlert(d1, "hardware", "removed", 4*time.Minute, `{"kind":"ram","old":{"model":"X"}}`)                   // high
	addAlert(d2, "update", "failed", 3*time.Minute, `{"from_version":"1.0.0","to_version":"1.1.0"}`)           // medium
	addAlert(d2, "hardware", "added", 2*time.Minute, `{"kind":"gpu","new":{"model":"Y"}}`)                     // low
	addAlert(d2, "tamper", "helper_killed", 30*24*time.Hour, `{}`)                                             // high, eski
	e.exec(`UPDATE device_alerts SET resolved_at = now() WHERE device_id = $1 AND kind = 'helper_killed'`, d2) // hal qilingan

	// --- Loglar: bitta manba tanlanganda ham ishlaydi (ustun nomlari har manbada bir xil)
	var ev struct {
		Items []struct {
			T, Kind, Hostname string
			Message           string `json:"message"`
		} `json:"items"`
	}
	e.call("GET", "/api/events?"+scope+"&type=log", "", nil, 200, &ev)
	if len(ev.Items) != 1 || ev.Items[0].Hostname != "LG-2" || ev.Items[0].Message != "disk to'ldi" {
		t.Fatalf("faqat loglar: %+v", ev.Items)
	}
	e.call("GET", "/api/events?"+scope+"&type=alert", "", nil, 200, &ev)
	if len(ev.Items) != 4 {
		t.Fatalf("faqat ogohlantirishlar (24 soatda 4 ta): %d", len(ev.Items))
	}
	e.call("GET", "/api/events?"+scope+"&q=test%20MAKTAB&type=status", "", nil, 200, &ev)
	if len(ev.Items) != 2 {
		t.Fatalf("maktab nomi bo'yicha qidiruv: %d", len(ev.Items))
	}
	e.call("GET", "/api/events?"+scope+"&q=yo%27q-nom", "", nil, 200, &ev)
	if len(ev.Items) != 0 {
		t.Fatalf("topilmaydigan qidiruv: %d", len(ev.Items))
	}

	// --- Loglar statistikasi: oxirgi 1 soat — 5 daqiqalik ustunlar, jami darajalar bo'yicha
	var st struct {
		Step       int            `json:"step_seconds"`
		Totals     map[string]int `json:"totals"`
		LastMinute int            `json:"last_minute"`
		Buckets    []struct {
			Info, Warn, Error int
		} `json:"buckets"`
	}
	since := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	e.call("GET", "/api/events/stats?"+scope+"&since="+since, "", nil, 200, &st)
	// 1 soatda: 2 holat (info + warn), 1 log (error), 4 ogohlantirish (tamper binary_missing — error, qolgan 3 tasi — warn)
	if st.Step != 300 || len(st.Buckets) < 12 || len(st.Buckets) > 13 {
		t.Fatalf("qadam/ustunlar: %d / %d", st.Step, len(st.Buckets))
	}
	if st.Totals["info"] != 1 || st.Totals["warn"] != 4 || st.Totals["error"] != 2 || st.Totals["total"] != 7 || st.LastMinute != 1 {
		t.Fatalf("jami: %+v, oxirgi daqiqa %d", st.Totals, st.LastMinute)
	}
	sum := 0
	for _, b := range st.Buckets {
		sum += b.Info + b.Warn + b.Error
	}
	if sum != 7 {
		t.Fatalf("ustunlar yig'indisi %d, kutilgan 7", sum)
	}
	e.call("GET", "/api/events/stats?since=2020-01-01", "", nil, 422, nil) // 31 kundan uzun

	// --- Xavflar ro'yxati: standart — hal qilinmaganlar, yangisidan; daraja turdan
	type alertRow struct {
		ID         int64
		Kind       string
		Severity   string
		ResolvedAt *string `json:"resolved_at"`
		Hostname   string
	}
	var list struct {
		Items      []alertRow `json:"items"`
		NextCursor *string    `json:"next_cursor"`
	}
	e.call("GET", "/api/alerts?"+scope, "", nil, 200, &list)
	got := []string{}
	for _, a := range list.Items {
		got = append(got, a.Kind+":"+a.Severity)
	}
	want := "added:low,failed:medium,removed:high,binary_missing:critical"
	if strings.Join(got, ",") != want || list.NextCursor != nil {
		t.Fatalf("ochiq xavflar:\n got %v\nwant %s", got, want)
	}
	// Kursor bilan sahifalash: 2 tadan — hammasi takrorsiz keladi
	seen := map[int64]bool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		path := "/api/alerts?" + scope + "&status=all&limit=2"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		e.call("GET", path, "", nil, 200, &list)
		for _, a := range list.Items {
			if seen[a.ID] {
				t.Fatalf("takrorlangan: %d", a.ID)
			}
			seen[a.ID] = true
		}
		if list.NextCursor == nil {
			break
		}
		cursor = *list.NextCursor
	}
	if len(seen) != 5 {
		t.Fatalf("sahifalab jami %d ta, kutilgan 5", len(seen))
	}
	e.call("GET", "/api/alerts?"+scope+"&status=resolved", "", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Kind != "helper_killed" || list.Items[0].ResolvedAt == nil {
		t.Fatalf("hal qilinganlar: %+v", list.Items)
	}
	e.call("GET", "/api/alerts?"+scope+"&severity=critical&severity=high", "", nil, 200, &list)
	if len(list.Items) != 2 {
		t.Fatalf("daraja filtri: %+v", list.Items)
	}
	e.call("GET", "/api/alerts?"+scope+"&category=update&q=lg-2", "", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Kind != "failed" {
		t.Fatalf("toifa + qidiruv: %+v", list.Items)
	}
	e.call("GET", "/api/alerts?status=nope", "", nil, 422, nil)
	e.call("GET", "/api/alerts?cursor=yomon", "", nil, 422, nil)

	// --- Xulosa: strip filtrsiz, chiplar darajadan boshqa filtrlar bilan
	var sum2 struct {
		Strip struct {
			Open        map[string]int `json:"open"`
			OpenDevices int            `json:"open_devices"`
			New24h      int            `json:"new_24h"`
			Resolved7d  int            `json:"resolved_7d"`
		} `json:"strip"`
		SeverityCounts map[string]int `json:"severity_counts"`
		ByKind         []struct {
			Kind, Severity  string
			Alerts, Devices int
		} `json:"by_kind"`
		TopSchools []struct {
			Name   string
			Alerts int
		} `json:"top_schools"`
		ChildLevel string `json:"child_level"`
		ByChild    []struct {
			Name   string
			Alerts int
		} `json:"by_child"`
	}
	e.call("GET", "/api/alerts/summary?"+scope+"&severity=critical", "", nil, 200, &sum2)
	so := sum2.Strip
	if so.Open["critical"] != 1 || so.Open["high"] != 1 || so.Open["medium"] != 1 || so.Open["low"] != 1 || so.OpenDevices != 2 || so.New24h != 4 || so.Resolved7d != 1 {
		t.Fatalf("strip: %+v", so)
	}
	if sum2.SeverityCounts["critical"] != 1 || sum2.SeverityCounts["low"] != 1 {
		t.Fatalf("daraja chiplari (daraja filtri hisobga olinmaydi): %+v", sum2.SeverityCounts)
	}
	if len(sum2.ByKind) != 1 || sum2.ByKind[0].Kind != "binary_missing" || len(sum2.TopSchools) != 1 || sum2.TopSchools[0].Alerts != 1 {
		t.Fatalf("turlar / maktablar (daraja filtri bilan): %+v %+v", sum2.ByKind, sum2.TopSchools)
	}
	if sum2.ChildLevel != "district" || len(sum2.ByChild) != 1 || sum2.ByChild[0].Alerts != 1 {
		t.Fatalf("bola tugunlar: %s %+v", sum2.ChildLevel, sum2.ByChild)
	}
}

// TestDistrictStats — tumanlar statistikasi (bo'sh tuman ham ro'yxatda) va maktablardagi ochiq xavflar soni.
func TestDistrictStats(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var regionID int
	_ = e.pool.QueryRow(ctx, `SELECT id FROM regions WHERE code = $1`, "r"+e.suffix).Scan(&regionID)
	scope := fmt.Sprintf("level=region&id=%d", regionID)
	school := e.schoolID()
	e.exec(`INSERT INTO districts (region_id, code, name) VALUES ($1, 'd2', 'Bo''sh tuman')`, regionID)
	e.exec(`UPDATE schools SET latitude = 41.3, longitude = 69.2 WHERE id = $1`, school)
	ids := map[string]string{}
	for i, st := range []string{"online", "online", "no_connection", "offline"} {
		var id string
		err := e.pool.QueryRow(ctx, `INSERT INTO devices (school_id, district_id, region_id, hostname, os, status, token_hash)
			SELECT s.id, s.district_id, d.region_id, $2, 'windows', $3, $4 FROM schools s JOIN districts d ON d.id = s.district_id WHERE s.id = $1
			RETURNING id`, school, fmt.Sprintf("DS-%d", i), st, fmt.Sprintf("ds-%d-%s", i, e.suffix)).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids[fmt.Sprint(i)] = id
	}
	e.exec(`UPDATE devices SET condition = 'broken' WHERE id = $1`, ids["3"])
	e.exec(`UPDATE devices SET uninstalled_at = now() WHERE id = $1`, ids["1"]) // o'chirilgan — hisoblanmaydi
	for _, dev := range []string{ids["0"], ids["0"], ids["2"]} {
		e.exec(`INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, occurred_at)
			SELECT id, region_id, district_id, school_id, 'hardware', 'removed', now() FROM devices WHERE id = $1`, dev)
	}
	e.exec(`UPDATE device_alerts SET resolved_at = now() WHERE id = (SELECT max(id) FROM device_alerts WHERE device_id = $1)`, ids["2"])

	var ds struct {
		Items []struct {
			Name         string `json:"name"`
			RegionName   string `json:"region_name"`
			Schools      int    `json:"schools"`
			Located      int    `json:"located"`
			Covered      int    `json:"schools_covered"`
			Devices      int    `json:"devices"`
			Online       int    `json:"online"`
			NoConnection int    `json:"no_connection"`
			Offline      int    `json:"offline"`
			Broken       int    `json:"broken"`
			OpenAlerts   int    `json:"open_alerts"`
			AlertDevices int    `json:"alert_devices"`
		} `json:"items"`
	}
	e.call("GET", "/api/stats/districts?"+scope, "", nil, 200, &ds)
	if len(ds.Items) != 2 || ds.Items[0].Name != "Bo'sh tuman" || ds.Items[0].Devices != 0 || ds.Items[0].Schools != 0 {
		t.Fatalf("tumanlar (bo'sh tuman ham, nom bo'yicha): %+v", ds.Items)
	}
	d := ds.Items[1]
	if d.Name != "Test tuman" || d.RegionName != "Test viloyat" || d.Schools != 1 || d.Located != 1 || d.Covered != 1 ||
		d.Devices != 3 || d.Online != 1 || d.NoConnection != 1 || d.Offline != 1 || d.Broken != 1 || d.OpenAlerts != 2 || d.AlertDevices != 1 {
		t.Fatalf("tuman statistikasi: %+v", d)
	}

	var sr struct {
		Items []struct {
			Devices    int `json:"devices"`
			OpenAlerts int `json:"open_alerts"`
		} `json:"items"`
	}
	e.call("GET", "/api/geo/schools?"+scope, "", nil, 200, &sr)
	if len(sr.Items) != 1 || sr.Items[0].Devices != 3 || sr.Items[0].OpenAlerts != 2 {
		t.Fatalf("maktab ochiq xavflari: %+v", sr.Items)
	}

	// Boshqa viloyat foydalanuvchisi: bu viloyat — 403, o'z doirasi — bo'sh
	e.exec(`INSERT INTO regions (code, name) VALUES ($1, 'Boshqa viloyat')`, "q"+e.suffix)
	hash, _ := auth.HashPassword("region-password-1")
	e.exec(`INSERT INTO users (username, password_hash, role, role_id, region_id) SELECT $1, $2, 'region', (SELECT id FROM roles WHERE code = 'region'), id FROM regions WHERE code = $3`, "dst"+e.suffix, hash, "q"+e.suffix)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	e.call("POST", "/api/auth/login", "", map[string]string{"username": "dst" + e.suffix, "password": "region-password-1"}, 200, &login)
	e.call("GET", "/api/stats/districts?"+scope, login.AccessToken, nil, 403, nil)
	e.call("GET", "/api/stats/districts", login.AccessToken, nil, 200, &ds)
	if len(ds.Items) != 0 {
		t.Fatalf("boshqa viloyat doirasi: %+v", ds.Items)
	}
}
