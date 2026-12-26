package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// DashboardHub — /ws/dashboard: admin panelga jonli xabarlar.
//
// Holat o'zgarishi va yangi ogohlantirishlar istalgan server instance'ida paydo bo'lishi
// mumkin, shuning uchun ular Redis `dashboard` kanaliga chiqariladi. Har instance kanalga
// bitta obuna bo'ladi va xabarni o'ziga ulangan brauzerlarga — faqat har birining
// doirasidagilarini (RBAC) — tarqatadi.
//
// Ulanish:  wss://host/ws/dashboard, birinchi xabar {"type":"auth","token":"<JWT>"}
// Javob:    {"type":"auth_ok"}, keyin {"type":"status", ...} va {"type":"alert", ...}
type DashboardHub struct {
	Pool *pgxpool.Pool
	RDB  *redis.Client
	JWT  auth.JWT
	Log  *slog.Logger

	mu      sync.RWMutex
	clients map[*dashClient]struct{}
}

type dashClient struct {
	user   auth.User
	send   chan []byte
	cancel context.CancelFunc
}

const (
	dashAuthTimeout     = 10 * time.Second
	dashRecheckInterval = time.Minute
)

// Run — Redis kanalini tinglaydi. ctx tugaganda qaytadi.
func (h *DashboardHub) Run(ctx context.Context) {
	sub := h.RDB.Subscribe(ctx, model.DashboardChannel)
	defer sub.Close()
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			h.broadcast([]byte(msg.Payload))
		}
	}
}

func (h *DashboardHub) broadcast(raw []byte) {
	var ev model.DashboardEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	path := auth.Path{RegionID: int32(ev.RegionID), DistrictID: ev.DistrictID, SchoolID: ev.SchoolID}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if !c.user.CanSee(path, auth.LevelSchool) {
			continue
		}
		// Ogohlantirish tafsiloti — faqat "xavflarni ko'rish" ruxsati borlarga
		if ev.Type == "alert" && !c.user.Can(auth.PermAlertsView) {
			continue
		}
		select {
		case c.send <- raw:
		default:
			c.cancel() // brauzer ulgurmayapti — uzamiz, u qayta ulanadi
		}
	}
}

// Shutdown — barcha brauzer ulanishlarini yopadi.
func (h *DashboardHub) Shutdown() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		c.cancel()
	}
}

func (h *DashboardHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Origin tekshiruvi (standart): faqat shu sayt sahifalari ulana oladi
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(4096)

	user, claims, err := h.authenticate(r.Context(), c)
	if err != nil {
		c.Close(4401, "auth failed")
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	client := &dashClient{user: user, send: make(chan []byte, 256), cancel: cancel}
	h.mu.Lock()
	if h.clients == nil {
		h.clients = make(map[*dashClient]struct{})
	}
	h.clients[client] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, client)
		h.mu.Unlock()
	}()

	// O'qish: brauzer faqat "ping" yuboradi; asosiysi — ulanish uzilganini bilish
	go func() {
		defer cancel()
		for {
			if _, _, err := c.Read(ctx); err != nil {
				return
			}
		}
	}()

	_ = write(ctx, c, []byte(`{"type":"auth_ok"}`))
	// Foydalanuvchi bloklansa, paroli almashtirilsa yoki roli/doirasi o'zgarsa — ochiq kanal ham
	// shunga moslashadi (aks holda qayta ulanguncha eski huquq bilan xabar olib turardi).
	recheck := time.NewTicker(dashRecheckInterval)
	defer recheck.Stop()
	for {
		select {
		case <-ctx.Done():
			c.Close(websocket.StatusGoingAway, "")
			return
		case <-recheck.C:
			fresh, err := auth.LoadUser(ctx, db.New(h.Pool), claims)
			if err != nil {
				c.Close(4401, "session revoked")
				return
			}
			h.mu.Lock()
			client.user = fresh
			h.mu.Unlock()
		case msg := <-client.send:
			if err := write(ctx, c, msg); err != nil {
				return
			}
		}
	}
}

func (h *DashboardHub) authenticate(ctx context.Context, c *websocket.Conn) (auth.User, auth.Claims, error) {
	actx, cancel := context.WithTimeout(ctx, dashAuthTimeout)
	defer cancel()
	_, data, err := c.Read(actx)
	if err != nil {
		return auth.User{}, auth.Claims{}, err
	}
	var msg struct {
		Type  string `json:"type"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &msg); err != nil || msg.Type != "auth" {
		return auth.User{}, auth.Claims{}, errors.New("birinchi xabar auth emas")
	}
	claims, err := h.JWT.Parse(msg.Token)
	if err != nil {
		return auth.User{}, auth.Claims{}, err
	}
	u, err := auth.LoadUser(ctx, db.New(h.Pool), claims)
	return u, claims, err
}

func write(ctx context.Context, c *websocket.Conn, data []byte) error {
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return c.Write(wctx, websocket.MessageText, data)
}
