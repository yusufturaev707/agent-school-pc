package ws

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/commands"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ingest"
	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/internal/server/presence"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// AgentHandler — /ws/agent endpoint'i.
//
// Ulanish tartibi:
//  1. agent `auth` {device_id, token} yuboradi (10 soniya ichida), server `auth_ok` qaytaradi;
//     token URL'da emas, birinchi xabarda — proxy loglariga tushmaydi.
//  2. agent `heartbeat`, `event`, `inventory`, `hw_alert` yuboradi;
//     server `ack` (DB'ga yozilgandan keyin) va `command` yuboradi.
type AgentHandler struct {
	Pool     *pgxpool.Pool
	Presence *presence.Tracker
	Writer   *ingest.Writer
	Commands *commands.Bus
	Conns    *Manager
	Log      *slog.Logger

	shuttingDown atomic.Bool
	active       sync.WaitGroup // ishlayotgan ulanishlar (graceful shutdown kutadi)
}

// Shutdown — graceful to'xtash: barcha ulanishlarni yopadi va ularning o'qish goroutine'lari
// tugashini kutadi (ko'pi bilan timeout). Holat "aloqa yo'q" ga o'tkazilmaydi — agentlar
// darhol boshqa instance'ga (yoki qayta ishga tushgan serverga) ulanadi.
//
// http.Server.Shutdown WebSocket (hijack qilingan) ulanishlarni kutmaydi — shuning uchun alohida.
func (h *AgentHandler) Shutdown(timeout time.Duration) {
	h.shuttingDown.Store(true)
	h.Conns.CloseAll(websocket.StatusGoingAway, "server restart")
	done := make(chan struct{})
	go func() {
		h.active.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		h.Log.Warn("ba'zi agent ulanishlari o'z vaqtida yopilmadi")
	}
}

func (h *AgentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.shuttingDown.Load() {
		http.Error(w, "server to'xtamoqda", http.StatusServiceUnavailable)
		return
	}
	h.active.Add(1)
	defer h.active.Done()

	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept javobni o'zi yozgan
	}
	c.SetReadLimit(protocol.MaxMessageBytes)
	ctx := r.Context()

	dev, err := h.authenticate(ctx, c)
	if err != nil {
		h.Log.Info("agent auth rad etildi", "remote", r.RemoteAddr, "err", err)
		if !errors.Is(err, errAuthTimeout) { // timeout'da ulanish allaqachon 4408 bilan yopilgan
			c.Close(protocol.CloseAuthFailed, "auth failed")
		}
		return
	}

	conn := newAgentConn(ctx, auth.RandomString(12), dev, c) // ulanish ID: 96 bit tasodifiy
	defer conn.cancel()
	if old := h.Conns.Register(conn); old != nil {
		old.Close(protocol.CloseReplaced, "replaced")
	}
	go conn.writeLoop()

	if data, err := protocol.Encode(protocol.AuthOK{}); err == nil {
		conn.enqueue(data)
	}
	if err := h.Presence.Connected(ctx, dev, conn.id); err != nil {
		h.Log.Error("presence: Redis xatosi", "device", dev.ID, "err", err)
	}
	h.deliverCommands(conn) // ulanmagan paytda navbatga qo'yilgan buyruqlar
	if ip := ClientIP(r); ip != "" {
		if err := db.New(h.Pool).SetDevicePublicIP(ctx, db.SetDevicePublicIPParams{ID: dev.UUID, PublicIp: ip}); err != nil {
			h.Log.Warn("public IP yozilmadi", "device", dev.ID, "err", err)
		}
	}

	status, reason := h.readLoop(conn)

	replaced := !h.Conns.Unregister(conn)
	conn.cancel()
	c.CloseNow()
	if replaced || h.shuttingDown.Load() {
		return // yangi ulanish bor yoki server to'xtayapti — holatga tegmaymiz
	}
	// Ulanish allaqachon yopilgan bo'lishi mumkin — Redis uchun alohida kontekst
	dctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h.Presence.Disconnected(dctx, dev, conn.id, status, reason)
}

var errAuthTimeout = errors.New("auth vaqti tugadi")

// authenticate — birinchi xabar `auth` bo'lishi va token device'nikiga mos kelishi shart.
func (h *AgentHandler) authenticate(ctx context.Context, c *websocket.Conn) (*model.Device, error) {
	// Vaqt tugasa ulanishni aniq kod (4408) bilan yopamiz — Read shu zahoti xato qaytaradi
	timer := time.AfterFunc(protocol.AuthTimeout, func() {
		_ = c.Close(protocol.CloseAuthTimeout, "auth timeout")
	})
	_, data, err := c.Read(ctx)
	if !timer.Stop() {
		return nil, errAuthTimeout
	}
	if err != nil {
		return nil, err
	}
	msg, err := protocol.Decode(data)
	if err != nil {
		return nil, err
	}
	a, ok := msg.(protocol.Auth)
	if !ok {
		return nil, errors.New("birinchi xabar auth emas")
	}
	id, err := store.ParseUUID(a.DeviceID)
	if err != nil {
		return nil, err
	}
	row, err := db.New(h.Pool).GetDeviceAuth(ctx, id)
	if err != nil {
		return nil, errors.New("device topilmadi")
	}
	if row.UninstalledAt != nil {
		return nil, errors.New("device o'chirilgan (uninstalled)")
	}
	if !auth.TokenMatches(a.Token, row.TokenHash) {
		return nil, errors.New("token noto'g'ri")
	}
	return &model.Device{
		UUID: id, ID: store.UUIDString(id),
		RegionID: row.RegionID, DistrictID: row.DistrictID, SchoolID: row.SchoolID,
	}, nil
}

// readLoop — ulanish yopilguncha xabarlarni o'qiydi. Qaytaradi: yangi holat va sabab.
func (h *AgentHandler) readLoop(conn *AgentConn) (status, reason string) {
	for {
		// Read deadline: shuncha vaqt hech narsa kelmasa ulanish o'lik hisoblanadi
		// (agent har 30-60 soniyada heartbeat yuboradi).
		rctx, cancel := context.WithTimeout(conn.ctx, protocol.ReadTimeout)
		_, data, err := conn.ws.Read(rctx)
		cancel()
		if err != nil {
			return disconnectStatus(err)
		}
		if err := h.handle(conn, data); err != nil {
			// Faqat kontekst bekor bo'lganda (ulanish yopilmoqda) — o'qishni to'xtatamiz
			return presence.NoConnection, presence.ReasonDisconnect
		}
	}
}

// disconnectStatus — agent ulanishni qanday yopganiga qarab holat:
// "shutdown" — kompyuter o'chirilmoqda, "sleep" — uyquga ketmoqda (ikkalasi offline),
// qolgani — "aloqa yo'q".
func disconnectStatus(err error) (string, string) {
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		switch ce.Reason {
		case protocol.CloseReasonShutdown:
			return presence.Offline, presence.ReasonShutdown
		case protocol.CloseReasonSleep:
			return presence.Offline, presence.ReasonSleep
		case protocol.CloseReasonAgentStop:
			return presence.NoConnection, presence.ReasonAgentStop
		}
	}
	return presence.NoConnection, presence.ReasonDisconnect
}

// handle — bitta xabarni qayta ishlaydi. Xato faqat ulanish yopilayotganda qaytadi.
func (h *AgentHandler) handle(conn *AgentConn, data []byte) error {
	msg, err := protocol.Decode(data)
	if err != nil {
		h.Log.Debug("tushunarsiz xabar", "device", conn.dev.ID, "err", err)
		return nil
	}
	now := time.Now()
	var it ingest.Item
	switch m := msg.(type) {
	case protocol.Heartbeat:
		h.Presence.Heartbeat(conn.dev, conn.id)
		return nil
	case protocol.Event:
		it, err = ingest.FromEvent(conn.dev, &m, now)
	case protocol.Inventory:
		it, err = ingest.FromInventory(conn.dev, &m, now)
	case protocol.HWAlert:
		it, err = ingest.FromHWAlert(conn.dev, &m, now)
	default:
		return nil // auth (takroriy) va boshqalar e'tiborsiz
	}
	if err != nil {
		// Buzuq hodisa: ack qilamiz, aks holda agent uni abadiy qayta yuboradi
		h.Log.Warn("hodisa rad etildi", "device", conn.dev.ID, "err", err)
		if id := msg.(protocol.Buffered).ID(); id != "" {
			conn.Ack([]string{id})
		}
		return nil
	}
	it.Acker = conn
	// Batch writer navbati to'la bo'lsa shu yerda kutamiz (backpressure)
	return h.Writer.Submit(conn.ctx, it)
}

// OnCommandSignal — Redis'dan "shu kompyuterga buyruq bor" signali keldi.
func (h *AgentHandler) OnCommandSignal(deviceID string) {
	if conn := h.Conns.Get(deviceID); conn != nil {
		h.deliverCommands(conn)
	}
}

func (h *AgentHandler) deliverCommands(conn *AgentConn) {
	ctx, cancel := context.WithTimeout(conn.ctx, 5*time.Second)
	defer cancel()
	cmds, err := h.Commands.Drain(ctx, conn.dev.ID)
	if err != nil {
		h.Log.Error("buyruqlarni olib bo'lmadi", "device", conn.dev.ID, "err", err)
	}
	for _, signed := range cmds {
		conn.SendCommand(signed)
	}
}
