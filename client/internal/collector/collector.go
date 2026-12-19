// Package collector — asosiy agent xizmati (minimal huquqli).
//
// Ishga tushganda:
//  1. config.yaml o'qiladi (buzilgan bo'lsa .bak dan tiklanadi)
//  2. lokal bufer ochiladi — BARCHA hodisalar avval shu yerga yoziladi
//  3. parallel goroutine'lar ishga tushadi (bitta root context'dan boshqariladi):
//     power tracker, MQTT, Helper server, inventar, update, Guardian kuzatuvi, bufer tozalash
//  4. to'xtash signalida hammasi tugashi kutiladi, bufer yopiladi.
package collector

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"schoolagent/internal/buffer"
	"schoolagent/internal/config"
	"schoolagent/internal/events"
	"schoolagent/internal/ipc"
	"schoolagent/internal/logging"
	"schoolagent/internal/mqttc"
	"schoolagent/internal/platform"
	"schoolagent/internal/power"
	"schoolagent/internal/secret"
	"schoolagent/internal/signing"
	"schoolagent/internal/svcrun"
	"schoolagent/internal/update"
	"schoolagent/internal/version"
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

	inventoryNow chan struct{} // "resend_inventory" buyrug'i
	seenNonces   map[string]time.Time
	tamperAt     map[string]time.Time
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
	hostname, _ := os.Hostname()
	c.emit.Emit(events.TypeAgentStatus, map[string]string{
		"agent_version": version.Version, "os_version": platform.OSVersion(), "hostname": hostname,
	})

	tracker := &power.Tracker{
		Emit: c.emit, StatePath: filepath.Join(c.Paths.StateDir, "power.json"),
		BootTime: platform.BootTime, Log: c.Log,
		// Windows Fast Startup uchun (Linux/macOS'da ikkalasi ham nil)
		SleptTotal: platform.SleptTotal, FastStartupSince: platform.FastStartupSince,
	}
	tracker.Start()

	mq, err := c.newMQTT()
	if err != nil {
		// Kalitlar o'qilmasa ham agent ishlashda davom etadi: hodisalar buferga yig'iladi
		c.Log.Error("MQTT sozlab bo'lmadi — faqat lokal buferga yozamiz", "err", err)
	}
	c.checker = c.newChecker()

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { tracker.Run(ctx, sys); return nil })
	if mq != nil {
		g.Go(func() error { return mq.Run(ctx) })
	}
	g.Go(func() error { return c.serveHelpers(ctx) })
	g.Go(func() error { c.inventoryLoop(ctx); return nil })
	g.Go(func() error { c.watchGuardian(ctx); return nil })
	g.Go(func() error { c.pruneLoop(ctx); return nil })
	g.Go(func() error { c.forwardLogs(ctx); return nil })
	if c.checker != nil {
		g.Go(func() error { c.checker.Run(ctx); return nil })
	}

	c.Log.Info("collector ishga tushdi", "version", version.Version, "device_id", cfg.DeviceID)
	err = g.Wait()
	c.Log.Info("collector to'xtadi")
	return err
}

func (c *Collector) newMQTT() (*mqttc.Client, error) {
	cfg := c.config()
	tlsCfg, err := c.tlsConfig(cfg.MQTTURL)
	if err != nil {
		return nil, err
	}
	if pub, err := os.ReadFile(filepath.Join(c.Paths.KeysDir, "command.pub")); err == nil {
		c.cmdKey, err = signing.ParsePublicKey(string(pub))
		if err != nil {
			c.Log.Error("command.pub yaroqsiz — server buyruqlari qabul qilinmaydi", "err", err)
		}
	}
	return mqttc.New(mqttc.Options{
		BrokerURL:   cfg.MQTTURL,
		DeviceID:    cfg.DeviceID,
		TopicPrefix: cfg.TopicPrefix,
		TLS:         tlsCfg,
		Version:     version.Version,
		Buffer:      c.buf,
		HeartbeatInterval: func() time.Duration {
			return time.Duration(c.config().HeartbeatIntervalSec) * time.Second
		},
		HealthFile: c.Paths.HealthFile(),
		OnCommand:  c.handleCommand,
		IsShutdown: svcrun.IsShuttingDown,
		Log:        c.Log,
	}), nil
}

// tlsConfig — mTLS: CA (broker'ni tekshirish) + device sertifikati va shaxsiy kaliti.
// tcp:// (faqat dev) bo'lsa TLS ishlatilmaydi.
func (c *Collector) tlsConfig(brokerURL string) (*tls.Config, error) {
	if strings.HasPrefix(brokerURL, "tcp://") || strings.HasPrefix(brokerURL, "mqtt://") {
		c.Log.Warn("MQTT shifrlanmagan (tcp://) — faqat sinov uchun!")
		return nil, nil
	}
	caPEM, err := os.ReadFile(filepath.Join(c.Paths.KeysDir, "ca.crt"))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("ca.crt yaroqsiz")
	}
	certPEM, err := os.ReadFile(filepath.Join(c.Paths.KeysDir, "device.crt"))
	if err != nil {
		return nil, err
	}
	keyPEM, err := c.secrets.Get(secret.DeviceKey)
	if err != nil {
		return nil, fmt.Errorf("device kaliti: %w", err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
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
func (c *Collector) tamper(what, detail string) {
	c.mu.Lock()
	if time.Since(c.tamperAt[what]) < 10*time.Minute {
		c.mu.Unlock()
		return
	}
	c.tamperAt[what] = time.Now()
	c.mu.Unlock()
	c.emit.Emit(events.TypeTamper, map[string]string{"what": what, "detail": detail})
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

// forwardLogs — ERROR loglarni serverga yuborish uchun buferga yozadi.
func (c *Collector) forwardLogs(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case rec := <-c.LogRecords:
			c.emit.Emit(events.TypeAgentLog, rec)
		}
	}
}
