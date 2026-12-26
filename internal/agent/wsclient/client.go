// Package wsclient — server bilan doimiy WebSocket (WSS) aloqasi (spec 5).
//
// Oqim:
//
//	ulanish -> auth -> auth_ok
//	bufer ──(event / inventory / hw_alert, har biri event_id bilan)──> server DB ga yozadi
//	      <──(ack [event_id...])──────────────────────────────────── shundan keyin buferdan o'chiramiz
//	heartbeat har 30–60 s, ping/pong har 30 s
//	      <──(command: imzolangan buyruq)
//
// Hodisa buferdan faqat server `ack` qilgandan keyin o'chiriladi: server uni DB'ga
// yozib bo'lgandan keyingina `ack` yuboradi. Ulanish uzilsa, tasdiqlanmagan hamma
// narsa qayta ulanishda tartib bilan qayta yuboriladi (server dublikatni event_id
// bo'yicha tashlab yuboradi).
package wsclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	minBackoff   = time.Second
	maxBackoff   = 60 * time.Second // spec 5: 1s -> 2s -> ... -> max 60s (+ jitter)
	stableAfter  = time.Minute      // shuncha ishlagan ulanishdan keyin backoff qaytadan 1s dan
	dialTimeout  = 30 * time.Second
	writeTimeout = 15 * time.Second

	maxInflight    = 1000             // javob (ack) kutilayotgan xabarlar soni
	readBatch      = 100              // buferdan bir martada o'qiladigan yozuvlar
	readBatchBytes = 512 * 1024       //
	ackTimeout     = 60 * time.Second // shuncha vaqt ack kelmasa — qayta yuboramiz
	suspendFlush   = 20               // uyqu / o'chish oldidan yuboriladigan hodisalar (ko'pi bilan)
)

// Options — klient sozlamalari.
type Options struct {
	URL      string // wss://monitoring.example.uz/ws/agent
	DeviceID string
	Token    string
	Version  string

	Buffer            *buffer.Store
	HeartbeatInterval func() time.Duration // config masofadan o'zgarishi mumkin
	HealthFile        string               // Guardian update health-check uchun
	OnCommand         func(signed string)  // imzoni chaqiruvchi tekshiradi
	IsShutdown        func() bool          // to'xtashda: kompyuter o'chyaptimi yoki faqat agent?
	Log               *slog.Logger
}

type Client struct {
	opts Options

	mu       sync.Mutex
	pause    *pause        // nil emas — kompyuter uxlayapti yoki o'chyapti: ulanmaymiz
	pauseSig chan struct{} // ishlayotgan session'ga "pause o'zgardi" signali
}

// pause — ulanish ataylab yopilgan holat (Suspend'dan Resume'gacha).
type pause struct {
	reason  string // protocol.CloseReason*
	resumed chan struct{}
}

func New(opts Options) *Client {
	return &Client{opts: opts, pauseSig: make(chan struct{}, 1)}
}

// Suspend — kompyuter hozir uxlaydi yoki o'chadi: ulanishni shu sabab bilan yopamiz va
// Resume'gacha qayta ulanmaymiz (aks holda server uni yana "online" deb belgilardi).
// Kutmaydi — yopishni session goroutine'i bajaradi.
func (c *Client) Suspend(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pause != nil {
		return
	}
	c.pause = &pause{reason: reason, resumed: make(chan struct{})}
	select {
	case c.pauseSig <- struct{}{}:
	default:
	}
}

// Resume — kompyuter uyg'ondi: darhol qayta ulanamiz.
func (c *Client) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pause != nil {
		close(c.pause.resumed)
		c.pause = nil
	}
}

func (c *Client) paused() *pause {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pause
}

// errPaused — ulanish Suspend tufayli yopildi (xato emas).
var errPaused = errors.New("kompyuter uyquga ketmoqda yoki o'chmoqda")

// errAuthRejected — server tokenni rad etdi (kompyuter o'chirilgan yoki token noto'g'ri).
var errAuthRejected = errors.New("server tokenni rad etdi")

// Run — ctx bekor qilinguncha ishlaydi: ulanadi, uzilsa backoff + jitter bilan qayta ulanadi.
func (c *Client) Run(ctx context.Context) error {
	backoff := minBackoff
	for {
		if p := c.paused(); p != nil {
			select {
			case <-ctx.Done():
				return nil
			case <-p.resumed:
			}
			backoff = minBackoff
		}
		started := time.Now()
		err := c.session(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, errPaused) {
			continue
		}
		if time.Since(started) > stableAfter {
			backoff = minBackoff
		}
		wait := backoff
		if errors.Is(err, errAuthRejected) {
			wait = maxBackoff // tokenni qayta-qayta urinish foydasiz — kamroq so'raymiz
		}
		// Jitter: bir vaqtda uzilgan minglab kompyuter bir vaqtda qayta ulanmasin
		wait = wait/2 + rand.N(wait/2+1)
		c.opts.Log.Warn("server bilan aloqa yo'q", "err", err, "retry_in", wait.Round(time.Millisecond))

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// session — bitta ulanishning butun hayoti. Faqat shu goroutine WebSocket'ga xabar yozadi
// (ping'dan tashqari).
func (c *Client) session(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	conn, _, err := websocket.Dial(dialCtx, c.opts.URL, nil)
	cancel()
	if err != nil {
		return fmt.Errorf("ulanish: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(protocol.MaxMessageBytes)

	if err := c.authenticate(ctx, conn); err != nil {
		return err
	}
	c.opts.Log.Info("server bilan WebSocket ulandi", "url", c.opts.URL)

	// O'qish va ping goroutine'lari ctx'dan MUSTAQIL: agent to'xtaganda (ctx bekor) ular
	// darhol to'xtasa, coder/websocket ulanishni keskin uzadi va "shutdown" close frame
	// serverga yetib bormaydi (server "o'chiq" o'rniga "aloqa yo'q" deb biladi).
	// Ular closeGracefully tugagach, session qaytganda (stop) to'xtaydi.
	sessCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	acks := make(chan []string, 16)
	readErr := make(chan error, 1)
	go c.readLoop(sessCtx, conn, acks, readErr)
	go c.pingLoop(sessCtx, conn)

	s := &sender{c: c, conn: conn, inflight: map[string]uint64{}}
	if err := s.heartbeat(ctx); err != nil {
		return err
	}
	if err := s.fill(ctx); err != nil {
		return err
	}

	interval := c.opts.HeartbeatInterval()
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	housekeeping := time.NewTicker(5 * time.Second)
	defer housekeeping.Stop()

	for {
		select {
		case <-ctx.Done():
			c.closeGracefully(conn, c.stopReason())
			return nil

		case <-c.pauseSig:
			p := c.paused()
			if p == nil {
				continue // eski signal: kompyuter allaqachon uyg'ongan
			}
			// Muzlashgacha 2–4 soniya bor: yangi hodisalarni ("shutdown") yuboramiz va yopamiz.
			// Buferda ko'p narsa yig'ilgan bo'lsa kutmaymiz — ular yo'qolmaydi, keyin ketadi.
			if err := s.fillUpTo(ctx, len(s.inflight)+suspendFlush); err != nil {
				return err
			}
			c.closeGracefully(conn, p.reason)
			return errPaused

		case err := <-readErr:
			return err

		case <-c.opts.Buffer.Notify():
			err = s.fill(ctx)

		case ids := <-acks:
			s.acked(ids)
			err = s.fill(ctx)

		case <-heartbeat.C:
			err = s.heartbeat(ctx)

		case <-housekeeping.C:
			if len(s.inflight) > 0 && time.Since(s.lastProgress) > ackTimeout {
				c.opts.Log.Warn("ack kelmadi — tasdiqlanmagan hodisalar qayta yuboriladi", "count", len(s.inflight))
				s.reset()
				err = s.fill(ctx)
			}
			if next := c.opts.HeartbeatInterval(); next != interval { // masofadan o'zgartirilgan
				interval = next
				heartbeat.Reset(interval)
			}
		}
		if err != nil {
			return err
		}
	}
}

// authenticate — birinchi xabar `auth`, javob `auth_ok` bo'lishi kerak.
func (c *Client) authenticate(ctx context.Context, conn *websocket.Conn) error {
	data, _ := protocol.Encode(protocol.Auth{DeviceID: c.opts.DeviceID, Token: c.opts.Token, Version: c.opts.Version})
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	if err := conn.Write(wctx, websocket.MessageText, data); err != nil {
		return fmt.Errorf("auth yuborilmadi: %w", err)
	}

	rctx, cancel2 := context.WithTimeout(ctx, protocol.AuthTimeout+5*time.Second)
	defer cancel2()
	_, reply, err := conn.Read(rctx)
	if err != nil {
		if websocket.CloseStatus(err) == protocol.CloseAuthFailed {
			return errAuthRejected
		}
		return fmt.Errorf("auth javobi kelmadi: %w", err)
	}
	if m, err := protocol.Decode(reply); err != nil || m.MessageType() != protocol.TypeAuthOK {
		return fmt.Errorf("kutilmagan javob (auth_ok o'rniga): %s", truncate(reply))
	}
	return nil
}

// readLoop — serverdan keladigan xabarlar. Har ReadTimeout ichida kamida bitta
// xabar kelishi shart emas (server faqat ack/command yuboradi), shuning uchun
// ulanish tirikligini ping/pong tekshiradi.
func (c *Client) readLoop(ctx context.Context, conn *websocket.Conn, acks chan<- []string, readErr chan<- error) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == protocol.CloseReplaced {
				err = fmt.Errorf("server shu kompyuterning boshqa ulanishini qabul qildi: %w", err)
			}
			readErr <- err
			return
		}
		m, err := protocol.Decode(data)
		if err != nil {
			c.opts.Log.Warn("serverdan noto'g'ri xabar", "err", err)
			continue
		}
		switch v := m.(type) {
		case protocol.Ack:
			select {
			case acks <- v.EventIDs:
			case <-ctx.Done():
				return
			}
		case protocol.Command:
			if c.opts.OnCommand != nil {
				c.opts.OnCommand(v.Signed)
			}
		}
	}
}

// pingLoop — pong kelmasa ulanish "yarim ochiq" (masalan, router uzib qo'ygan) — yopamiz.
func (c *Client) pingLoop(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(protocol.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(ctx, writeTimeout)
		err := conn.Ping(pctx)
		cancel()
		if err != nil && ctx.Err() == nil {
			c.opts.Log.Warn("ping'ga javob kelmadi — ulanish yopiladi", "err", err)
			conn.CloseNow()
			return
		}
	}
}

// stopReason — agent to'xtayapti: kompyuter o'chayotgani uchunmi yoki faqat agentning o'zimi.
func (c *Client) stopReason() string {
	if c.opts.IsShutdown != nil && c.opts.IsShutdown() {
		return protocol.CloseReasonShutdown
	}
	return protocol.CloseReasonAgentStop
}

// closeGracefully — ulanishni sababi bilan yopadi: server holatni shundan biladi.
func (c *Client) closeGracefully(conn *websocket.Conn, reason string) {
	done := make(chan struct{})
	go func() {
		_ = conn.Close(websocket.StatusNormalClosure, reason)
		close(done)
	}()
	select { // to'xtash 15 soniyadan oshmasligi kerak (spec 10.1)
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// ---------------------------------------------------------------- yuborish

type sender struct {
	c            *Client
	conn         *websocket.Conn
	cursor       uint64            // buferdagi oxirgi yuborilgan kalit
	inflight     map[string]uint64 // event_id -> bufer kaliti (ack kutilmoqda)
	lastProgress time.Time         // oxirgi ack (yoki yangi yuborish boshlangan) vaqt
}

func (s *sender) write(ctx context.Context, data []byte) error {
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return s.conn.Write(wctx, websocket.MessageText, data)
}

// fill — buferdan keyingi xabarlarni ack kutilayotganlar soni limitigacha yuboradi.
func (s *sender) fill(ctx context.Context) error { return s.fillUpTo(ctx, maxInflight) }

func (s *sender) fillUpTo(ctx context.Context, limit int) error {
	limit = min(limit, maxInflight)
	for len(s.inflight) < limit {
		recs, err := s.c.opts.Buffer.ReadAfter(s.cursor, min(readBatch, limit-len(s.inflight)), readBatchBytes)
		if err != nil {
			return fmt.Errorf("bufer: %w", err)
		}
		if len(recs) == 0 {
			return nil
		}
		var broken []uint64
		for _, r := range recs {
			s.cursor = r.Key
			id := eventID(r.Payload)
			if id == "" { // buzilgan yozuv — hech qachon tasdiqlanmaydi, o'chiramiz
				broken = append(broken, r.Key)
				continue
			}
			if err := s.write(ctx, r.Payload); err != nil {
				return fmt.Errorf("yuborish: %w", err)
			}
			if len(s.inflight) == 0 {
				s.lastProgress = time.Now()
			}
			s.inflight[id] = r.Key
		}
		if len(broken) > 0 {
			s.c.opts.Log.Warn("buferda buzilgan yozuvlar o'chirildi", "count", len(broken))
			_ = s.c.opts.Buffer.Delete(broken)
		}
	}
	return nil
}

// acked — server tasdiqlagan hodisalarni buferdan o'chiradi.
func (s *sender) acked(ids []string) {
	keys := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if key, ok := s.inflight[id]; ok {
			keys = append(keys, key)
			delete(s.inflight, id)
		}
	}
	if len(keys) == 0 {
		return
	}
	s.lastProgress = time.Now()
	if err := s.c.opts.Buffer.Delete(keys); err != nil {
		s.c.opts.Log.Warn("buferdan o'chirib bo'lmadi", "err", err)
	}
}

// reset — tasdiqlanmagan hamma narsa boshidan qayta yuboriladi.
func (s *sender) reset() {
	s.inflight = map[string]uint64{}
	s.cursor = 0
}

func (s *sender) heartbeat(ctx context.Context) error {
	data, _ := protocol.Encode(protocol.Heartbeat{TS: time.Now().UTC()})
	if err := s.write(ctx, data); err != nil {
		return fmt.Errorf("heartbeat: %w", err)
	}
	s.c.writeHealth()
	return nil
}

// writeHealth — Guardian yangi versiya "sog'lom" ekanini shu fayldan biladi:
// server tokenni qabul qilgan ulanishda heartbeat muvaffaqiyatli yuborildi.
func (c *Client) writeHealth() {
	if c.opts.HealthFile == "" {
		return
	}
	data, _ := json.Marshal(map[string]any{"version": c.opts.Version, "last_ok": time.Now().UTC()})
	_ = os.WriteFile(c.opts.HealthFile, data, 0o640)
}

// eventID — bufer yozuvidan event_id ni o'qiydi (butun xabarni parse qilmasdan).
func eventID(payload []byte) string {
	var v struct {
		EventID string `json:"event_id"`
	}
	if json.Unmarshal(payload, &v) != nil {
		return ""
	}
	return v.EventID
}

func truncate(b []byte) string {
	if len(b) > 200 {
		return string(b[:200]) + "..."
	}
	return string(b)
}
