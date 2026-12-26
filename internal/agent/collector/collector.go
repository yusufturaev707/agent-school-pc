// Package collector — asosiy agent xizmati (minimal huquqli).
//
// Ishga tushganda:
//  1. config.yaml o'qiladi (buzilgan bo'lsa .bak dan tiklanadi)
//  2. lokal bufer ochiladi — BARCHA hodisalar avval shu yerga yoziladi
//  3. parallel goroutine'lar ishga tushadi (bitta root context'dan boshqariladi):
//     power tracker, WebSocket (server bilan aloqa), Helper server, inventar, update,
//     Guardian kuzatuvi, bufer tozalash
//  4. to'xtash signalida hammasi tugashi kutiladi, bufer yopiladi.
package collector

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/config"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/events"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/logging"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/power"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/secret"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/usage"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/wsclient"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	bufferMaxBytes = 200 << 20           // 200 MB
	bufferMaxAge   = 30 * 24 * time.Hour // 30 kun
)

type Collector struct {
	Paths    platform.Paths
	Log      *slog.Logger
	LogLevel *slog.LevelVar
	// LogRecords — logger'dan kelgan ERROR yozuvlari (main.go yaratadi). Serverga yuboriladi.
	LogRecords <-chan logging.Record

	mu      sync.Mutex
	cfg     config.Config
	buf     *buffer.Store
	emit    *events.Emitter
	secrets secret.Store
	cmdKey  ed25519.PublicKey
	checker *update.Checker

	inventoryNow   chan struct{}         // "resend_inventory" buyrug'i
	peripheralsNow chan struct{}         // "resend_inventory": tashqi qurilmalar ham qayta yuboriladi
	iconsNow       chan struct{}         // dasturlar ro'yxati yangilandi — ikonkalarni tekshirish
	iconSrc        map[string]string     // ikonka kaliti -> DisplayIcon (mu bilan)
	helperIcons    map[string]usage.Icon // Helper ajratgan ikonkalar (mu bilan)
	seenNonces     map[string]time.Time
	tamperAt       map[string]time.Time
}

func (c *Collector) config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// Run — svcrun.RunFunc.
func (c *Collector) Run(ctx context.Context, sys <-chan svcrun.SystemEvent) error {
	cfg, restored, err := config.Load(c.Paths.ConfigFile)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	c.cfg = cfg
	c.LogLevel.Set(logging.ParseLevel(cfg.LogLevel))
	c.inventoryNow = make(chan struct{}, 1)
	c.peripheralsNow = make(chan struct{}, 1)
	c.iconsNow = make(chan struct{}, 1)
	c.seenNonces = map[string]time.Time{}
	c.tamperAt = map[string]time.Time{}
	c.secrets = secret.New(c.Paths.SecretsDir)

	if err := os.MkdirAll(c.Paths.StateDir, 0o750); err != nil {
		return err
	}
	c.buf, err = buffer.Open(c.Paths.BufferFile(), bufferMaxBytes, bufferMaxAge)
	if err != nil {
		return fmt.Errorf("bufer: %w", err)
	}
	defer c.buf.Close()
	c.emit = &events.Emitter{Buffer: c.buf, Log: c.Log}

	if restored {
		c.Log.Warn("config buzilgan edi — .bak dan tiklandi")
		c.tamper("config_restored", "config.yaml yaroqsiz edi, oxirgi ishlagan nusxa tiklandi")
	}
	lastStatus := c.emitStatus(protocol.AgentStatusPayload{})

	tracker := &power.Tracker{
		Emit: c.emit, StatePath: filepath.Join(c.Paths.StateDir, "power.json"),
		BootTime: platform.BootTime, Log: c.Log,
		// Windows Fast Startup uchun (Linux/macOS'da hammasi nil)
		SleptTotal: platform.SleptTotal, FastStartupSince: platform.FastStartupSince,
		ShutdownRequested: platform.ShutdownRequested,
	}
	tracker.Start()

	c.loadCommandKey()
	ws, err := c.newWSClient()
	if err != nil {
		// Token o'qilmasa ham agent ishlashda davom etadi: hodisalar buferga yig'iladi
		c.Log.Error("WebSocket sozlab bo'lmadi — faqat lokal buferga yozamiz", "err", err)
	} else {
		// Uyqu yoki Fast Startup bilan o'chishda server sababini darhol bilsin
		tracker.OnSuspend, tracker.OnResume = ws.Suspend, ws.Resume
	}
	c.checker = c.newChecker()

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { tracker.Run(ctx, sys); return nil })
	if ws != nil {
		g.Go(func() error { return ws.Run(ctx) })
	}
	g.Go(func() error { return c.serveHelpers(ctx) })
	g.Go(func() error { c.inventoryLoop(ctx); return nil })
	g.Go(func() error { c.peripheralsLoop(ctx); return nil })
	g.Go(func() error { c.iconsLoop(ctx); return nil })
	g.Go(func() error { c.watchGuardian(ctx); return nil })
	g.Go(func() error { c.pruneLoop(ctx); return nil })
	g.Go(func() error { c.statusLoop(ctx, lastStatus); return nil })
	g.Go(func() error { c.forwardLogs(ctx); return nil })
	if c.checker != nil {
		g.Go(func() error { c.checker.Run(ctx); return nil })
	}

	c.Log.Info("collector ishga tushdi", "version", version.Version, "device_id", cfg.DeviceID)
	err = g.Wait()
	c.Log.Info("collector to'xtadi")
	return err
}

// loadCommandKey — server buyruqlari va uninstall kodlari imzosini tekshirish kaliti.
func (c *Collector) loadCommandKey() {
	pub, err := os.ReadFile(filepath.Join(c.Paths.KeysDir, "command.pub"))
	if err == nil {
		c.cmdKey, err = protocol.ParsePublicKey(string(pub))
	}
	if err != nil {
		c.Log.Error("command.pub o'qilmadi — server buyruqlari qabul qilinmaydi", "err", err)
	}
}

func (c *Collector) newWSClient() (*wsclient.Client, error) {
	token, err := c.secrets.Get(secret.DeviceToken)
	if err != nil {
		return nil, fmt.Errorf("device token: %w", err)
	}
	cfg := c.config()
	return wsclient.New(wsclient.Options{
		URL:      cfg.WSURL,
		DeviceID: cfg.DeviceID,
		Token:    string(token),
		Version:  version.Version,
		Buffer:   c.buf,
		HeartbeatInterval: func() time.Duration {
			return time.Duration(c.config().HeartbeatIntervalSec) * time.Second
		},
		HealthFile: c.Paths.HealthFile(),
		OnCommand:  c.handleCommand,
		IsShutdown: svcrun.IsShuttingDown,
		Log:        c.Log,
	}), nil
}

func (c *Collector) newChecker() *update.Checker {
	token, err := c.secrets.Get(secret.DeviceToken)
	if err != nil {
		c.Log.Error("device token o'qilmadi — auto-update ishlamaydi", "err", err)
		return nil
	}
	return update.NewChecker(update.Checker{
		ServerURL:  func() string { return c.config().ServerURL },
		Channel:    func() string { return c.config().UpdateChannel },
		Token:      string(token),
		StagingDir: c.Paths.StagingDir,
		HTTP:       &http.Client{Timeout: 30 * time.Minute},
		Log:        c.Log,
		ApplyUpdate: func(ctx context.Context, v string) error {
			_, err := ipc.Call(ctx, ipc.GuardianEndpoint, ipc.Request{Cmd: ipc.CmdApplyUpdate, Version: v}, 30*time.Second)
			return err
		},
	})
}

// tamper — shubhali holat haqida serverga xabar (bir xil turini 10 daqiqada bir marta).
func (c *Collector) tamper(what, detail string) { c.tamperSince(what, detail, time.Now()) }

// tamperSince — hodisa hozir emas, `ts` da sodir bo'lgan (tekshirib, keyin xabar berilganda).
func (c *Collector) tamperSince(what, detail string, ts time.Time) {
	c.mu.Lock()
	if time.Since(c.tamperAt[what]) < 10*time.Minute {
		c.mu.Unlock()
		return
	}
	c.tamperAt[what] = time.Now()
	c.mu.Unlock()
	c.emit.EmitAt(protocol.KindTamper, ts, protocol.TamperPayload{What: what, Detail: detail})
}

func (c *Collector) pruneLoop(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := c.buf.Prune(time.Now()); err != nil {
				c.Log.Warn("bufer tozalashda xato", "err", err)
			} else if n > 0 {
				c.Log.Warn("bufer to'lgan — eski hodisalar o'chirildi", "count", n)
			}
		}
	}
}

// statusInterval — tarmoq manzili (DHCP, Wi-Fi almashishi) o'zgarganini tekshirish oralig'i.
const statusInterval = 5 * time.Minute

// currentStatus — agent_status uchun joriy qiymatlar: versiya, OS, hostname, tizim UUID'i
// va serverga chiqadigan tarmoq kartasi (ichki IP, MAC).
func (c *Collector) currentStatus() protocol.AgentStatusPayload {
	hostname, _ := os.Hostname()
	n := platform.ActiveNet(c.config().ServerURL)
	return protocol.AgentStatusPayload{
		AgentVersion: version.Version, OSVersion: platform.OSVersion(), Hostname: hostname,
		MachineUUID: platform.MachineUUID(), LocalIP: n.LocalIP, MAC: n.MAC, NetIface: n.Iface,
	}
}

// emitStatus — joriy holat oxirgi yuborilgandan farq qilsa, agent_status yuboradi.
// Bo'sh prev — birinchi marta (har doim yuboriladi). Qaytaradi: endi "oxirgi yuborilgan".
func (c *Collector) emitStatus(prev protocol.AgentStatusPayload) protocol.AgentStatusPayload {
	cur := c.currentStatus()
	if prev.AgentVersion != "" && cur == prev {
		return prev
	}
	c.emit.Emit(protocol.KindAgentStatus, cur)
	return cur
}

// statusLoop — kompyuter boshqa tarmoqqa ulansa yoki DHCP yangi IP bersa, server ham bilsin.
// Kompyuter yoqilgan paytda tarmoq hali bo'lmasligi mumkin — keyingi tekshiruvda to'ldiriladi.
func (c *Collector) statusLoop(ctx context.Context, last protocol.AgentStatusPayload) {
	t := time.NewTicker(statusInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			last = c.emitStatus(last)
		}
	}
}

// forwardLogs — ERROR loglarni serverga yuborish uchun buferga yozadi.
func (c *Collector) forwardLogs(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case rec := <-c.LogRecords:
			c.emit.Emit(protocol.KindAgentLog, protocol.AgentLogPayload{Level: rec.Level, Msg: rec.Message, Attrs: rec.Attrs})
		}
	}
}
