package collector

import (
	"context"
	"encoding/json"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/config"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/logging"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcctl"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// handleCommand — serverdan WebSocket orqali kelgan imzolangan buyruq (protocol.CommandPayload).
// Imzo, qabul qiluvchi, muddat va nonce tekshirilgandan keyingina bajariladi.
func (c *Collector) handleCommand(signed string) {
	if c.cmdKey == nil {
		return
	}
	payload, err := protocol.VerifyToken(signed, c.cmdKey)
	if err != nil {
		c.Log.Warn("imzosiz yoki soxta buyruq rad etildi", "err", err)
		c.tamper("bad_command_signature", err.Error())
		return
	}
	var cmd protocol.CommandPayload
	if err := json.Unmarshal(payload, &cmd); err != nil {
		return
	}
	now := time.Now()
	cfg := c.config()
	if cmd.T != protocol.SignedCommand || cmd.DeviceID != cfg.DeviceID || now.Unix() > cmd.Expires || !c.freshNonce(cmd.Nonce, now) {
		c.Log.Warn("buyruq rad etildi (boshqa device, muddati o'tgan yoki takroriy)", "cmd", cmd.Cmd)
		return
	}

	c.Log.Info("server buyrug'i", "cmd", cmd.Cmd)
	switch cmd.Cmd {
	case protocol.CmdResendInventory:
		select {
		case c.inventoryNow <- struct{}{}:
		default:
		}
		select {
		case c.peripheralsNow <- struct{}{}:
		default:
		}
	case protocol.CmdUpdate:
		if c.checker != nil {
			c.checker.Trigger()
		}
	case protocol.CmdConfig:
		c.applyRemoteConfig(cfg, cmd.Args)
	default:
		c.Log.Warn("noma'lum buyruq", "cmd", cmd.Cmd)
	}
}

func (c *Collector) applyRemoteConfig(cfg config.Config, args map[string]any) {
	next, err := cfg.ApplyRemote(args)
	if err != nil {
		c.Log.Error("masofaviy config rad etildi", "err", err)
		return
	}
	if err := config.Save(c.Paths.ConfigFile, next); err != nil {
		c.Log.Error("config saqlanmadi", "err", err)
		return
	}
	c.mu.Lock()
	c.cfg = next
	c.mu.Unlock()
	c.LogLevel.Set(logging.ParseLevel(next.LogLevel))
	c.Log.Info("config masofadan yangilandi", "heartbeat", next.HeartbeatIntervalSec, "log_level", next.LogLevel)
}

func (c *Collector) freshNonce(nonce string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, at := range c.seenNonces { // muddati o'tganlarini tozalaymiz (buyruq 10 daqiqa amal qiladi)
		if now.Sub(at) > 15*time.Minute {
			delete(c.seenNonces, n)
		}
	}
	if nonce == "" || !c.seenNonces[nonce].IsZero() {
		return false
	}
	c.seenNonces[nonce] = now
	return true
}

// watchGuardian — Guardian va Collector bir-birini kuzatadi (spec 10.2).
// Har daqiqada Guardian'dan holat va to'plangan xabarnomalarni olamiz.
func (c *Collector) watchGuardian(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	down := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		resp, err := ipc.Call(ctx, ipc.GuardianEndpoint, ipc.Request{Cmd: ipc.CmdStatus}, 10*time.Second)
		if err != nil {
			if ctx.Err() != nil || svcrun.IsShuttingDown() {
				return // kompyuter o'chyapti: ikkala xizmat ham to'xtayapti — bu buzilish emas
			}
			if !down {
				c.Log.Error("guardian javob bermayapti", "err", err)
				c.tamper("guardian_down", err.Error())
				down = true
			}
			// Windows: service DACL Collector'ga Guardian'ni ishga tushirishga ruxsat beradi.
			// Linux/macOS: systemd/launchd o'zi qayta ishga tushiradi (Restart=always / KeepAlive).
			_ = svcctl.Start(platform.GuardianService)
			continue
		}
		down = false

		var st ipc.GuardianStatus
		if json.Unmarshal(resp.Data, &st) != nil {
			continue
		}
		for _, n := range st.Notices {
			switch n.Type {
			case protocol.KindTamper, protocol.KindUpdateStatus:
				c.emit.EmitAt(n.Type, n.TS, n.Data)
			}
		}
	}
}
