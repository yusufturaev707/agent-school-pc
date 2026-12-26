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

	"github.com/yusufturaev707/agent-school-pc/internal/agent/icons"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/usage"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// ExitAlreadyRunning — shu sessiyada Helper allaqachon ishlayotgan bo'lsa chiqish kodi.
const ExitAlreadyRunning = 3

const (
	sampleInterval = time.Second
	sendInterval   = 30 * time.Second
	maxPending     = 2000 // Collector bilan aloqa yo'q paytda xotirada saqlanadigan sessiyalar
	maxIcons       = 300  // bitta sessiyada ajratiladigan ikonkalar (har dastur bir marta)
	iconsPerTick   = 10   // har yuborishda nechta yangi ikonka ajratiladi (CPU'ni band qilmaslik uchun)
)

type Helper struct {
	Log *slog.Logger
	// Outdated — yangi versiya o'rnatilib, bu nusxa eskirganmi (Windows; nil bo'lsa tekshirilmaydi).
	// Eskirgan bo'lsa Helper to'g'ri chiqadi ("bye" bilan) va Guardian yangisini ishga tushiradi.
	Outdated func() bool

	agg     usage.Aggregator
	pending []usage.Session
	conn    net.Conn

	iconSeen  map[string]bool // exe yo'li -> ikonkasi ko'rib chiqildi
	iconQueue []string        // hali ajratilmagan yo'llar
	iconOut   []usage.Icon    // ajratilgan, lekin hali yuborilmagan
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
			h.stop()
			return nil

		case now := <-sample.C:
			app, path, ok := usage.Foreground()
			if !ok {
				app, path = "", ""
			}
			h.agg.Observe(now, app, path, usage.IdleTime())
			h.noteIcon(path)

		case now := <-send.C:
			h.queue(h.agg.Flush(now))
			h.extractIcons()
			h.flush(ctx)
			if h.Outdated != nil && h.Outdated() {
				h.Log.Info("yangi versiya o'rnatilgan — Helper chiqadi, Guardian yangisini ishga tushiradi")
				h.stop()
				return nil
			}
		}
	}
}

// stop — qolgan ma'lumotni yuborib, Collector'ga "bye" bilan xayrlashadi.
func (h *Helper) stop() {
	h.queue(h.agg.Flush(time.Now()))
	h.flush(context.Background())
	h.write(usage.Message{Type: "bye"}) // Collector "to'g'ri chiqdi" deb biladi
	h.closeConn()
}

// noteIcon — yangi dastur ko'rildi: ikonkasi keyingi yuborishda ajratiladi.
func (h *Helper) noteIcon(path string) {
	if path == "" || len(h.iconSeen) >= maxIcons {
		return
	}
	if h.iconSeen == nil {
		h.iconSeen = map[string]bool{}
	}
	if !h.iconSeen[path] {
		h.iconSeen[path] = true
		h.iconQueue = append(h.iconQueue, path)
	}
}

func (h *Helper) extractIcons() {
	n := min(len(h.iconQueue), iconsPerTick)
	for _, path := range h.iconQueue[:n] {
		data, sum, err := icons.Extract(path, protocol.IconSize)
		if err != nil {
			h.Log.Debug("ikonka ajratilmadi", "path", path, "err", err)
			continue
		}
		h.iconOut = append(h.iconOut, usage.Icon{Key: protocol.ExeIconKey(path), SHA256: sum, PNG: data})
	}
	h.iconQueue = h.iconQueue[n:]
}

func (h *Helper) queue(sessions []usage.Session) {
	h.pending = append(h.pending, sessions...)
	if over := len(h.pending) - maxPending; over > 0 {
		h.pending = h.pending[over:] // eng eskilarini tashlaymiz
	}
}

// flush — to'plangan sessiyalarni Collector'ga yuboradi; aloqa bo'lmasa keyingi safar.
func (h *Helper) flush(ctx context.Context) {
	if len(h.pending) == 0 && len(h.iconOut) == 0 {
		return
	}
	if h.conn == nil {
		if !h.connect(ctx) {
			return
		}
	}
	if len(h.pending) > 0 && h.write(usage.Message{Type: "usage", Sessions: h.pending}) {
		h.pending = nil
	}
	for len(h.iconOut) > 0 && h.conn != nil {
		if !h.write(usage.Message{Type: "icon", Icon: &h.iconOut[0]}) {
			return
		}
		h.iconOut = h.iconOut[1:]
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
