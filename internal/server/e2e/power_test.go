package e2e

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/events"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/wsclient"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// TestSleepAndFastStartupStatus — kompyuter uxlaganda va Fast Startup bilan o'chirilganda panel
// buni darhol va sababi bilan ko'rsatadi. Kutilmagan uzilishda esa "o'chiq" yoki "yoniq" deb da'vo
// qilmaydi: holat no_connection, xronologiyada — unknown.
func TestSleepAndFastStartupStatus(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dev := e.enroll("PC-SLEEP")

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	buf, err := buffer.Open(t.TempDir()+"/buffer.db", 64<<20, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	client := wsclient.New(wsclient.Options{
		URL: e.wsURL("/ws/agent"), DeviceID: dev.DeviceID, Token: dev.DeviceToken, Version: "1.0.0",
		Buffer: buf, HeartbeatInterval: func() time.Duration { return 30 * time.Second }, Log: log,
	})
	agentCtx, stopAgent := context.WithCancel(ctx)
	agentDone := make(chan struct{})
	go func() { _ = client.Run(agentCtx); close(agentDone) }()

	type card struct {
		Status       string `json:"status"`
		StatusReason string `json:"status_reason"`
		Hostname     string `json:"hostname"` // ichki struct maydonlari ham o'z joyida qolgan
	}
	waitCard := func(status, reason string) {
		t.Helper()
		var c card
		waitFor(t, "kartochka: "+status+"/"+reason, func() bool {
			e.call("GET", "/api/devices/"+dev.DeviceID, "", nil, 200, &c)
			return c.Status == status && c.StatusReason == reason
		})
		if c.Hostname != "PC-SLEEP" {
			t.Fatalf("kartochka: %+v", c)
		}
	}
	type timelineResp struct {
		Segments []struct {
			State string `json:"state"`
		} `json:"segments"`
		Totals map[string]int `json:"totals"`
		Power  []struct {
			Kind string `json:"kind"`
		} `json:"power_events"`
		Status []struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"status_events"`
	}
	timeline := func() (r timelineResp) {
		t.Helper()
		q := fmt.Sprintf("?from=%s&to=%s", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		e.call("GET", "/api/devices/"+dev.DeviceID+"/timeline"+q, "", nil, 200, &r)
		return r
	}
	lastState := func(r timelineResp) string {
		if len(r.Segments) == 0 {
			return ""
		}
		return r.Segments[len(r.Segments)-1].State
	}

	waitCard("online", "connect")

	// --- qopqoq yopildi: uyqu. Statistikada — "o'chiq", kartochkada sababi ko'rinadi
	client.Suspend(protocol.CloseReasonSleep)
	waitCard("offline", "sleep")
	if s := e.redisStatus(dev.DeviceID); s != "offline" {
		t.Fatalf("Redis holati %q", s)
	}
	time.Sleep(1100 * time.Millisecond) // segmentlar soniya aniqligida
	if r := timeline(); lastState(r) != "off" || r.Status[len(r.Status)-1].Reason != "sleep" {
		t.Fatalf("uyqudagi timeline: %+v", r)
	}

	// --- uyg'ondi
	client.Resume()
	waitCard("online", "connect")

	// --- "Shut down" (Fast Startup): hodisa ulanish yopilishidan oldin yetib boradi
	(&events.Emitter{Buffer: buf, Log: log}).EmitAt(protocol.KindPower, time.Now(), protocol.PowerPayload{Kind: protocol.PowerShutdown})
	client.Suspend(protocol.CloseReasonShutdown)
	waitCard("offline", "shutdown")
	waitFor(t, "shutdown hodisasi kompyuter hali o'chiq turganda DB'da", func() bool {
		return e.count(`SELECT count(*) FROM power_events WHERE device_id = $1 AND kind = 'shutdown'`, dev.DeviceID) == 1
	})
	stopAgent()
	<-agentDone
	waitCard("offline", "shutdown") // agent to'xtashi holatni o'zgartirmaydi

	// --- kutilmagan uzilish: yoniqmi, o'chiqmi — noma'lum
	raw := e.rawAgent(ctx, dev)
	waitCard("online", "connect")
	raw.CloseNow()
	waitCard("no_connection", "disconnect")
	time.Sleep(1100 * time.Millisecond)
	if r := timeline(); lastState(r) != "unknown" || r.Totals["unknown"] < 1 || len(r.Power) != 1 {
		t.Fatalf("uzilgandan keyingi timeline: %+v", r)
	}
}
