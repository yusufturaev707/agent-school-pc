// Package helper — foydalanuvchi sessiyasida ishlaydigan kichik jarayon (agent --helper).
//
// Nega alohida jarayon? Windows service "Session 0" da ishlaydi va foydalanuvchi
// ekranidagi oynalarni ko'ra olmaydi. Shuning uchun Guardian har bir tizimga
// kirgan foydalanuvchi uchun Helper'ni o'sha foydalanuvchi huquqida ishga tushiradi.
//
// Helper hech qanday maxfiy narsaga ega emas, tarmoqqa chiqmaydi: faqat
// foreground dasturni kuzatib, Collector'ga pipe orqali yuboradi.
package helper

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/usage"
)

// ExitAlreadyRunning — shu sessiyada Helper allaqachon ishlayotgan bo'lsa chiqish kodi.
const ExitAlreadyRunning = 3

const (
	sampleInterval = time.Second
	sendInterval   = 30 * time.Second
	maxPending     = 2000 // Collector bilan aloqa yo'q paytda xotirada saqlanadigan sessiyalar
)

type Helper struct {
	Log *slog.Logger

	agg     usage.Aggregator
	pending []usage.Session
	conn    net.Conn
}

// Run — ctx bekor qilinguncha (logoff yoki kompyuter o'chishi) ishlaydi.
func (h *Helper) Run(ctx context.Context) error {
	sample := time.NewTicker(sampleInterval)
	defer sample.Stop()
	send := time.NewTicker(sendInterval)
	defer send.Stop()

	for {
		select {
		case <-ctx.Done():
			h.queue(h.agg.Flush(time.Now()))
			h.flush(context.Background())
			h.write(usage.Message{Type: "bye"}) // Collector "to'g'ri chiqdi" deb biladi
			h.closeConn()
			return nil

		case now := <-sample.C:
			app, path, ok := usage.Foreground()
			if !ok {
				app, path = "", ""
			}
			h.agg.Observe(now, app, path, usage.IdleTime())

		case now := <-send.C:
			h.queue(h.agg.Flush(now))
			h.flush(ctx)
		}
	}
}

func (h *Helper) queue(sessions []usage.Session) {
	h.pending = append(h.pending, sessions...)
	if over := len(h.pending) - maxPending; over > 0 {
		h.pending = h.pending[over:] // eng eskilarini tashlaymiz
	}
}

// flush — to'plangan sessiyalarni Collector'ga yuboradi; aloqa bo'lmasa keyingi safar.
func (h *Helper) flush(ctx context.Context) {
	if len(h.pending) == 0 {
		return
	}
	if h.conn == nil {
		if !h.connect(ctx) {
			return
		}
	}
	if h.write(usage.Message{Type: "usage", Sessions: h.pending}) {
		h.pending = nil
	}
}

func (h *Helper) connect(ctx context.Context) bool {
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := ipc.Dial(dialCtx, ipc.HelperEndpoint)
	if err != nil {
		h.Log.Debug("collector'ga ulanib bo'lmadi", "err", err)
		return false
	}
	h.conn = conn
	return h.write(usage.Message{Type: "hello", PID: os.Getpid()})
}

func (h *Helper) write(msg usage.Message) bool {
	if h.conn == nil {
		return false
	}
	_ = h.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := json.NewEncoder(h.conn).Encode(msg); err != nil {
		h.Log.Debug("collector'ga yozib bo'lmadi", "err", err)
		h.closeConn()
		return false
	}
	return true
}

func (h *Helper) closeConn() {
	if h.conn != nil {
		h.conn.Close()
		h.conn = nil
	}
}
