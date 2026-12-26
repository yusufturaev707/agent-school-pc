package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/usage"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const maxSessionsPerMessage = 5000

// serveHelpers — Helper jarayonlaridan dastur ishlatilishi ma'lumotlarini qabul qiladi.
//
// Helper oddiy foydalanuvchi huquqida ishlaydi — u ISHONCHSIZ manba. Shuning uchun
// har bir sessiya tekshiriladi: vaqtlar mantiqiy, uzunliklar chegaralangan.
func (c *Collector) serveHelpers(ctx context.Context) error {
	l, err := ipc.Listen(ipc.HelperEndpoint)
	for err != nil { // masalan, socket papkasi hali tayyor emas — 30 soniyadan keyin qayta urinamiz
		c.Log.Error("helper pipe ochilmadi", "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(30 * time.Second):
		}
		l, err = ipc.Listen(ipc.HelperEndpoint)
	}
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			time.Sleep(time.Second)
			continue
		}
		go c.handleHelper(ctx, conn)
	}
}

func (c *Collector) handleHelper(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	ended := sessionEnded(conn) // ulanish uzilgach seansni bilib bo'lmaydi — hozir aniqlab olamiz
	clean := false              // Helper "bye" yubordimi (logoff / o'chirish)?
	sc := ipc.LineReader(conn)
	for sc.Scan() {
		var msg usage.Message
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			c.Log.Warn("helper'dan noto'g'ri xabar", "err", err)
			return
		}
		switch msg.Type {
		case "hello":
			c.Log.Debug("helper ulandi", "pid", msg.PID)
		case "usage":
			c.acceptSessions(msg.Sessions)
		case "icon":
			c.acceptIcon(msg.Icon)
		case "bye":
			clean = true
		}
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		c.Log.Warn("helper'dan juda uzun xabar") // ulanishni o'zimiz uzyapmiz — Helper tirik
		return
	}
	if clean {
		return
	}
	gone := time.Now()
	exit := helperExit{Gone: gone, SessionEnded: ended, ShutdownRequested: platform.ShutdownRequested, ShuttingDown: svcrun.IsShuttingDown}
	switch reason := exit.wait(ctx, helperGoneGrace, helperGoneCheck); reason {
	case "":
		c.Log.Warn("helper kutilmaganda uzildi")
		c.tamperSince("helper_killed", "Helper jarayoni 'bye' xabarisiz to'xtadi", gone)
	default:
		c.Log.Info("helper xayrlashmay to'xtadi — ogohlantirish shart emas", "reason", reason)
	}
}

const (
	// Helper uzilgach shuncha vaqt "seans tugayaptimi?" deb kutamiz. Windows dasturlarni seans
	// yopilishidan bir necha soniya OLDIN to'xtatadi, shuning uchun darhol xulosa qilib bo'lmaydi.
	helperGoneGrace = 20 * time.Second
	helperGoneCheck = 2 * time.Second
	// "Shut down" bosilgandan Helper to'xtaguncha o'tishi mumkin bo'lgan vaqt: boshqa dastur
	// "saqlansinmi?" deb so'rab turgan bo'lishi mumkin
	helperShutdownLookback = 2 * time.Minute
)

// helperExit — "bye"siz uzilgan Helper: uni kimdir o'ldirdimi yoki seansning o'zi tugadimi?
//
// O'chirish, qayta yuklash va hisobdan chiqishda Windows seansdagi HAMMA dasturni to'xtatadi.
// Bu himoya buzilishi emas. Foydalanuvchi ishlab turgan seansda Helper'ning o'zi yo'qolsa —
// bu ogohlantirish.
type helperExit struct {
	Gone              time.Time
	SessionEnded      func() bool                            // Helper ishlagan seans yopildimi (nil — bilib bo'lmaydi)
	ShutdownRequested func(from, to time.Time) (bool, error) // nil — Linux/macOS
	ShuttingDown      func() bool
}

// wait — sabab topilsa uni darhol qaytaradi; grace ichida topilmasa bo'sh satr (o'ldirilgan).
func (h helperExit) wait(ctx context.Context, grace, every time.Duration) string {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		// Tartib muhim: Fast Startup'da kompyuter shu kutish o'rtasida muzlab, ertasi kuni davom etishi
		// mumkin. Shuning uchun avval sabab qidiriladi, vaqt tugagani keyin tekshiriladi.
		if reason := h.reason(ctx); reason != "" {
			return reason
		}
		if time.Since(h.Gone) >= grace {
			return ""
		}
		select {
		case <-ctx.Done():
		case <-t.C:
		}
	}
}

func (h helperExit) reason(ctx context.Context) string {
	switch {
	case ctx.Err() != nil:
		return "collector to'xtayapti"
	case h.ShuttingDown != nil && h.ShuttingDown():
		return "kompyuter o'chyapti"
	case h.SessionEnded != nil && h.SessionEnded():
		return "foydalanuvchi seansi tugadi"
	}
	if h.ShutdownRequested != nil {
		if yes, err := h.ShutdownRequested(h.Gone.Add(-helperShutdownLookback), time.Now()); err == nil && yes {
			return "kompyuterni o'chirish so'ralgan"
		}
	}
	return ""
}

// sessionEnded — shu ulanishdagi Helper seansi yopilganini tekshiruvchi funksiya.
// nil — seansni ko'rib bo'lmaydi (Linux/macOS yoki ruxsat yo'q): bu holda "seans yo'q" degan javobga
// ishonib bo'lmaydi, aks holda haqiqiy o'ldirish ham ogohlantirishsiz qolardi.
func sessionEnded(conn net.Conn) func() bool {
	session, ok := ipc.ClientSession(conn)
	if !ok {
		return nil
	}
	if on, err := platform.SessionLoggedOn(session); err != nil || !on {
		return nil
	}
	return func() bool {
		on, err := platform.SessionLoggedOn(session)
		return err == nil && !on
	}
}

func (c *Collector) acceptSessions(sessions []usage.Session) {
	if len(sessions) > maxSessionsPerMessage {
		sessions = sessions[:maxSessionsPerMessage]
	}
	now := time.Now()
	for _, s := range sessions {
		if !validSession(s, now) {
			continue
		}
		c.emit.EmitAt(protocol.KindAppUsage, s.Start, protocol.AppUsagePayload{
			App: s.App, Path: s.Path, Seconds: s.Seconds,
			Start: s.Start.UTC().Truncate(time.Second), End: s.End.UTC().Truncate(time.Second),
		})
	}
}

func validSession(s usage.Session, now time.Time) bool {
	duration := s.End.Sub(s.Start)
	switch {
	case s.App == "" || len(s.App) > 260 || len(s.Path) > 1024:
		return false
	case !s.End.After(s.Start) || duration > 24*time.Hour:
		return false
	case s.End.After(now.Add(time.Minute)) || s.Start.Before(now.Add(-48*time.Hour)):
		return false
	case s.Seconds < 1 || time.Duration(s.Seconds)*time.Second > duration+2*time.Second:
		return false
	}
	return true
}
