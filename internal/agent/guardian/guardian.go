// Package guardian — kichik, yuqori huquqli (SYSTEM/root) xizmat.
//
// Vazifalari:
//   - watchdog: Collector to'xtasa — qayta ishga tushiradi
//   - update: Collector yuklagan faylni tekshirib o'rnatadi, kerak bo'lsa rollback
//   - himoya: fayl/xizmat ACL'larini davriy tiklaydi
//   - Windows: har bir tizimga kirgan foydalanuvchi uchun Helper'ni ishga tushiradi
//
// Guardian TARMOQQA UMUMAN CHIQMAYDI va port ochmaydi. Collector bilan faqat
// lokal pipe/socket orqali, qat'iy belgilangan buyruqlar bilan gaplashadi.
// Serverga aytadigan gaplari (tamper, update natijasi) "notice" sifatida
// navbatda turadi va Collector ularni `status` buyrug'i bilan olib ketadi.
package guardian

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcctl"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

const (
	watchdogInterval = 15 * time.Second
	protectInterval  = 5 * time.Minute
	healthInterval   = 30 * time.Second
	maxNotices       = 500
)

type Guardian struct {
	Paths platform.Paths
	Log   *slog.Logger
	// Protect — fayl va xizmat himoyasini qayta qo'llaydi (install paketidan beriladi).
	Protect func(platform.Paths) error

	installer *update.Installer
	mu        sync.Mutex
	notices   []ipc.Notice
	lastAlert map[string]time.Time
}

func (g *Guardian) Run(ctx context.Context, _ <-chan svcrun.SystemEvent) error {
	g.lastAlert = map[string]time.Time{}
	g.installer = &update.Installer{Paths: g.Paths, Log: g.Log, Notify: g.notifyUpdate}

	// Avval himoya: ACL'lar va (Linux/macOS) socket papkasining egasi to'g'ri bo'lsin
	g.protect()

	listener, err := ipc.Listen(ipc.GuardianEndpoint)
	if err != nil {
		return err
	}
	g.Log.Info("guardian ishga tushdi")

	eg, ctx := errgroup.WithContext(ctx)
	eg.Go(func() error { return ipc.Serve(ctx, listener, g.handle, g.Log) })
	eg.Go(func() error { g.every(ctx, watchdogInterval, g.watchdog); return nil })
	eg.Go(func() error { g.every(ctx, protectInterval, g.protect); return nil })
	eg.Go(func() error { g.every(ctx, healthInterval, g.installer.CheckHealth); return nil })
	eg.Go(func() error { runHelperLauncher(ctx, g.Paths, g.Log); return nil })
	err = eg.Wait()
	g.Log.Info("guardian to'xtadi")
	return err
}

// handle — Collector'dan kelgan buyruq. Ro'yxatda yo'q buyruq rad etiladi.
func (g *Guardian) handle(ctx context.Context, req ipc.Request) ipc.Response {
	switch req.Cmd {
	case ipc.CmdStatus:
		st, _ := g.installer.LoadState()
		return ipc.OKResponse(ipc.GuardianStatus{CurrentVersion: st.Current, Notices: g.takeNotices()})

	case ipc.CmdApplyUpdate:
		if !update.ValidVersion(req.Version) {
			return ipc.Response{Error: "versiya formati noto'g'ri"}
		}
		// Asinxron: Apply Collector'ni qayta ishga tushiradi — javobni kutib qolmasin
		go func() {
			if err := g.installer.Apply(req.Version); err != nil {
				g.Log.Error("update o'rnatilmadi", "version", req.Version, "err", err)
			}
		}()
		return ipc.OKResponse(nil)

	case ipc.CmdHardware:
		comps, err := inventory.CollectHardware(ctx)
		if err != nil {
			g.Log.Warn("hardware inventarida qisman xato", "err", err)
		}
		return ipc.OKResponse(comps)

	case ipc.CmdUserSoftware:
		list, err := inventory.CollectUserSoftware(ctx)
		if err != nil {
			return ipc.Response{Error: err.Error()}
		}
		return ipc.OKResponse(list)

	default:
		g.Log.Warn("noma'lum buyruq rad etildi", "cmd", req.Cmd)
		return ipc.Response{Error: "noma'lum buyruq"}
	}
}

// watchdog — Collector ishlayaptimi? To'xtagan bo'lsa ishga tushiradi.
func (g *Guardian) watchdog() {
	st, err := svcctl.Query(platform.CollectorService)
	if err != nil {
		g.Log.Warn("collector holatini o'qib bo'lmadi", "err", err)
		return
	}
	if !st.Running {
		if g.installer.RecentlyRestarted() {
			return // update/rollback: Collector'ni o'zimiz qayta ishga tushiryapmiz — tamper emas
		}
		g.Log.Warn("collector to'xtagan — qayta ishga tushirilmoqda")
		g.tamper("collector_stopped", "Guardian collector'ni qayta ishga tushirdi")
		if err := svcctl.Start(platform.CollectorService); err != nil {
			g.Log.Error("collector'ni ishga tushirib bo'lmadi", "err", err)
		}
		return
	}
	g.installer.ObservePID(st.PID)
}

// protect — ACL'larni tiklaydi va joriy versiya binary'si joyida ekanini tekshiradi.
func (g *Guardian) protect() {
	if g.Protect != nil {
		if err := g.Protect(g.Paths); err != nil {
			g.Log.Error("himoyani qo'llab bo'lmadi", "err", err)
		}
	}
	st, err := g.installer.LoadState()
	if err != nil || st.Current == "" {
		return
	}
	bin := filepath.Join(g.Paths.VersionsDir(), st.Current, platform.AgentBinary)
	if _, err := os.Stat(bin); err != nil {
		g.tamper("binary_missing", bin)
	}
}

func (g *Guardian) notifyUpdate(result, from, to, reason string) {
	g.addNotice(ipc.Notice{Type: "update_status", TS: time.Now().UTC(), Data: map[string]any{
		"result": result, "from_version": from, "to_version": to, "reason": reason,
	}})
}

// tamper — bir xil ogohlantirishni 10 daqiqada bir martadan ko'p yubormaymiz.
func (g *Guardian) tamper(what, detail string) {
	g.mu.Lock()
	last := g.lastAlert[what]
	if time.Since(last) < 10*time.Minute {
		g.mu.Unlock()
		return
	}
	g.lastAlert[what] = time.Now()
	g.mu.Unlock()
	g.addNotice(ipc.Notice{Type: "tamper", TS: time.Now().UTC(), Data: map[string]any{"what": what, "detail": detail}})
}

func (g *Guardian) addNotice(n ipc.Notice) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.notices = append(g.notices, n)
	if over := len(g.notices) - maxNotices; over > 0 {
		g.notices = g.notices[over:]
	}
}

func (g *Guardian) takeNotices() []ipc.Notice {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.notices
	g.notices = nil
	return out
}

func (g *Guardian) every(ctx context.Context, d time.Duration, fn func()) {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}
