package collector

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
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
	clean := false // Helper "bye" yubordimi (logoff / o'chirish)?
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
		case "bye":
			clean = true
		}
	}
	// Collector o'zi to'xtayotgan bo'lsa — bu tamper emas
	if !clean && ctx.Err() == nil {
		c.Log.Warn("helper kutilmaganda uzildi")
		c.tamper("helper_killed", "Helper jarayoni 'bye' xabarisiz to'xtadi")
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
