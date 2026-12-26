package collector

import (
	"crypto/ed25519"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/config"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/events"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const testDevice = "11111111-2222-3333-4444-555555555555"

func newCommandCollector(t *testing.T) (*Collector, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	buf, err := buffer.Open(filepath.Join(dir, "buffer.db"), 1<<20, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { buf.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Defaults()
	cfg.ServerURL, cfg.WSURL, cfg.DeviceID, cfg.SchoolID = "https://m.example.uz", "wss://m.example.uz/ws/agent", testDevice, 1
	c := &Collector{
		Paths: platform.Paths{ConfigFile: filepath.Join(dir, "config.yaml")}, Log: log, LogLevel: new(slog.LevelVar),
		cfg: cfg, buf: buf, emit: &events.Emitter{Buffer: buf, Log: log}, cmdKey: pub,
		inventoryNow: make(chan struct{}, 1), peripheralsNow: make(chan struct{}, 1),
		seenNonces: map[string]time.Time{}, tamperAt: map[string]time.Time{},
	}
	return c, priv
}

func sign(t *testing.T, key ed25519.PrivateKey, edit func(*protocol.CommandPayload)) string {
	t.Helper()
	p := protocol.CommandPayload{
		T: protocol.SignedCommand, DeviceID: testDevice, Cmd: protocol.CmdResendInventory,
		Nonce: protocol.NewULID(), Expires: time.Now().Add(time.Minute).Unix(),
	}
	if edit != nil {
		edit(&p)
	}
	s, err := protocol.SignToken(key, p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// executed — "ro'yxatni qayta yubor" buyrug'i bajarildimi.
func executed(c *Collector) bool {
	select {
	case <-c.inventoryNow:
		<-c.peripheralsNow
		return true
	default:
		return false
	}
}

func TestCommandOnlyFromServerForThisDevice(t *testing.T) {
	c, key := newCommandCollector(t)
	good := sign(t, key, nil)
	c.handleCommand(good)
	if !executed(c) {
		t.Fatal("to'g'ri buyruq bajarilmadi")
	}
	c.handleCommand(good)
	if executed(c) {
		t.Fatal("ushlab olingan buyruq ikkinchi marta bajarildi (replay)")
	}
	for name, edit := range map[string]func(*protocol.CommandPayload){
		"boshqa kompyuter":     func(p *protocol.CommandPayload) { p.DeviceID = "99999999-2222-3333-4444-555555555555" },
		"muddati o'tgan":       func(p *protocol.CommandPayload) { p.Expires = time.Now().Add(-2 * time.Second).Unix() },
		"nonce yo'q":           func(p *protocol.CommandPayload) { p.Nonce = "" },
		"o'chirish kodi":       func(p *protocol.CommandPayload) { p.T = protocol.SignedUninstall },
		"ro'yxatda yo'q nomli": func(p *protocol.CommandPayload) { p.Cmd = "shell" },
	} {
		c.handleCommand(sign(t, key, edit))
		if executed(c) {
			t.Errorf("%s: bajarilmasligi kerak edi", name)
		}
	}
	if n, _, _ := c.buf.Stats(); n != 0 {
		t.Errorf("imzosi to'g'ri buyruqlar tamper emas, xabarlar: %d", n)
	}

	_, stranger, _ := ed25519.GenerateKey(nil)
	for _, bad := range []string{sign(t, stranger, nil), good[:len(good)-4], "", "axlat"} {
		c.handleCommand(bad)
	}
	if executed(c) {
		t.Fatal("soxta imzoli buyruq bajarildi")
	}
	if n, _, _ := c.buf.Stats(); n != 1 { // bir xil ogohlantirish 10 daqiqada bir marta
		t.Fatalf("soxta buyruq haqida ogohlantirishlar: %d, kutilgan 1", n)
	}
}

func TestRemoteConfigIsLimitedAndSaved(t *testing.T) {
	c, key := newCommandCollector(t)
	send := func(args map[string]any) {
		c.handleCommand(sign(t, key, func(p *protocol.CommandPayload) { p.Cmd, p.Args = protocol.CmdConfig, args }))
	}
	send(map[string]any{"heartbeat_interval_sec": 45, "log_level": "debug"})
	if got := c.config(); got.HeartbeatIntervalSec != 45 || got.LogLevel != "debug" || c.LogLevel.Level() != slog.LevelDebug {
		t.Fatalf("config: %+v, log darajasi %v", got, c.LogLevel.Level())
	}
	saved, restored, err := config.Load(c.Paths.ConfigFile)
	if err != nil || restored || saved != c.config() {
		t.Fatalf("diskdagi config: %+v restored=%v err=%v", saved, restored, err)
	}

	before, _ := os.ReadFile(c.Paths.ConfigFile)
	for _, args := range []map[string]any{
		{"server_url": "https://evil.example"},                    // server manzili masofadan o'zgarmaydi
		{"log_level": "info", "device_id": "x"},                   // bittasi taqiqlangan bo'lsa — hammasi rad
		{"heartbeat_interval_sec": 86400}, {"log_level": "baqir"}, // chegaradan tashqari
	} {
		send(args)
	}
	after, _ := os.ReadFile(c.Paths.ConfigFile)
	if c.config() != saved || string(before) != string(after) {
		t.Fatalf("yaroqsiz o'zgarish qo'llandi: %+v", c.config())
	}
}
