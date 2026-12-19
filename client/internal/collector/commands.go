package collector

import (
	"context"
	"encoding/json"
	"time"

	"schoolagent/internal/config"
	"schoolagent/internal/events"
	"schoolagent/internal/ipc"
	"schoolagent/internal/logging"
	"schoolagent/internal/platform"
	"schoolagent/internal/signing"
	"schoolagent/internal/svcctl"
)

// command — serverdan kelgan imzolangan buyruq (backend: routers/devices.py send_command).
type command struct {
	Type     string         `json:"t"`   // "cmd"
	DeviceID string         `json:"d"`   // aynan shu kompyuter uchunmi
	Cmd      string         `json:"cmd"` // resend_inventory | check_update | config_update
	Args     map[string]any `json:"args"`
	Nonce    string         `json:"n"` // qayta yuborishdan (replay) himoya
	Expires  int64          `json:"e"` // unix vaqt
}

// handleCommand — imzo, qabul qiluvchi, muddat va nonce tekshirilgandan keyingina bajariladi.
func (c *Collector) handleCommand(raw []byte) {
	if c.cmdKey == nil {
		return
	}
	payload, err := signing.VerifyToken(string(raw), c.cmdKey)
	if err != nil {
		c.Log.Warn("imzosiz yoki soxta buyruq rad etildi", "err", err)
		c.tamper("bad_command_signature", err.Error())
		return
	}
	var cmd command
	if err := json.Unmarshal(payload, &cmd); err != nil {
		return
	}
	now := time.Now()
	cfg := c.config()
	if cmd.Type != "cmd" || cmd.DeviceID != cfg.DeviceID || now.Unix() > cmd.Expires || !c.freshNonce(cmd.Nonce, now) {
		c.Log.Warn("buyruq rad etildi (boshqa device, muddati o'tgan yoki takroriy)", "cmd", cmd.Cmd)
		return
	}

	c.Log.Info("server buyrug'i", "cmd", cmd.Cmd)
	switch cmd.Cmd {
	case "resend_inventory":
		select {
		case c.inventoryNow <- struct{}{}:
		default:
		}
	case "check_update":
		if c.checker != nil {
			c.checker.Trigger()
		}
	case "config_update":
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
			case events.TypeTamper, events.TypeUpdateStatus:
				c.emit.EmitAt(n.Type, n.TS, n.Data)
			}
		}
	}
}
