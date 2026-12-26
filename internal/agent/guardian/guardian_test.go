package guardian

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

func newGuardian(t *testing.T) *Guardian {
	t.Helper()
	t.Setenv("SCHOOLAGENT_HOME", t.TempDir())
	g := &Guardian{Paths: platform.Get(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), lastAlert: map[string]time.Time{}}
	g.installer = &update.Installer{Paths: g.Paths, Log: g.Log, Notify: g.notifyUpdate}
	if err := os.MkdirAll(g.Paths.VersionsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	return g
}

func status(t *testing.T, g *Guardian) ipc.GuardianStatus {
	t.Helper()
	resp := g.handle(context.Background(), ipc.Request{Cmd: ipc.CmdStatus})
	var st ipc.GuardianStatus
	if !resp.OK || json.Unmarshal(resp.Data, &st) != nil {
		t.Fatalf("status: %+v", resp)
	}
	return st
}

// Guardian SYSTEM huquqida ishlaydi: ro'yxatdan tashqari buyruq va fayl yo'li qabul qilinmasligi kerak.
func TestHandleRejectsUnknownInput(t *testing.T) {
	g := newGuardian(t)
	for _, req := range []ipc.Request{
		{}, {Cmd: "exec"}, {Cmd: "STATUS"},
		{Cmd: ipc.CmdApplyUpdate}, {Cmd: ipc.CmdApplyUpdate, Version: `..\..\Windows\System32`}, {Cmd: ipc.CmdApplyUpdate, Version: "1.0"},
	} {
		if resp := g.handle(context.Background(), req); resp.OK || resp.Error == "" {
			t.Errorf("%+v qabul qilindi", req)
		}
	}
}

func TestNoticesDeliveredOnce(t *testing.T) {
	g := newGuardian(t)
	g.tamper("collector_stopped", "1")
	g.tamper("collector_stopped", "2") // 10 daqiqa ichida takror yuborilmaydi
	g.notifyUpdate("installed", "1.0.0", "1.1.0", "")
	st := status(t, g)
	if len(st.Notices) != 2 || st.Notices[0].Type != "tamper" || st.Notices[1].Data["to_version"] != "1.1.0" {
		t.Fatalf("xabarlar: %+v", st.Notices)
	}
	if again := status(t, g); len(again.Notices) != 0 {
		t.Fatalf("xabarlar ikki marta berildi: %+v", again.Notices)
	}
	g.lastAlert["collector_stopped"] = time.Now().Add(-11 * time.Minute)
	g.tamper("collector_stopped", "3")
	if st := status(t, g); len(st.Notices) != 1 {
		t.Fatal("10 daqiqadan keyingi yangi hodisa yo'qoldi")
	}

	// Collector uzoq vaqt ishlamasa ham xotira cheksiz o'smaydi, eng yangilari qoladi
	for i := range maxNotices + 25 {
		g.addNotice(ipc.Notice{Type: "tamper", Data: map[string]any{"i": i}})
	}
	st = status(t, g)
	if len(st.Notices) != maxNotices || st.Notices[maxNotices-1].Data["i"] != float64(maxNotices+24) {
		t.Fatalf("navbat: %d ta", len(st.Notices))
	}
}

func TestProtectReportsMissingBinary(t *testing.T) {
	g := newGuardian(t)
	calls := 0
	g.Protect = func(platform.Paths) error { calls++; return nil }
	g.protect() // hali state.json yo'q — ogohlantirish ham yo'q
	if err := os.WriteFile(g.Paths.GuardianState(), []byte(`{"current":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(g.Paths.VersionsDir(), "1.0.0", platform.AgentBinary)
	_ = os.MkdirAll(filepath.Dir(bin), 0o755)
	_ = os.WriteFile(bin, []byte("x"), 0o755)
	g.protect()
	if st := status(t, g); len(st.Notices) != 0 || st.CurrentVersion != "1.0.0" {
		t.Fatalf("hammasi joyida, lekin: %+v", st)
	}
	_ = os.Remove(bin)
	g.protect()
	if st := status(t, g); len(st.Notices) != 1 || st.Notices[0].Data["what"] != "binary_missing" {
		t.Fatalf("agent fayli o'chirilgani sezilmadi: %+v", st.Notices)
	}
	if calls != 3 {
		t.Fatalf("himoya %d marta qo'llandi, kutilgan 3", calls)
	}
}
