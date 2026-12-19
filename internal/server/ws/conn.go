// Package ws — WebSocket endpoint'lari: /ws/agent (kompyuterlar) va /ws/dashboard (admin panel).
//
// Har bir agent ulanishi uchun:
//   - bitta O'QISH goroutine'i (ServeHTTP ichida): xabarlarni qabul qiladi, 90s read deadline;
//   - bitta YOZISH goroutine'i: `send` kanalidan oladi va WebSocket'ga yozadi.
//
// WebSocket'ga faqat yozish goroutine'i yozadi — boshqalar (batch writer ack'lari, buyruqlar)
// xabarni kanalga qo'yadi. Ulanish context.Context'ga bog'langan: u bekor qilinsa ikkala
// goroutine ham tugaydi.
package ws

import (
	"context"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	sendBuffer   = 256
	writeTimeout = 10 * time.Second
)

// AgentConn — bitta agent ulanishi.
type AgentConn struct {
	id   string // ulanish ID (Redis'dagi alive kaliti qiymati)
	dev  *model.Device
	ws   *websocket.Conn
	send chan []byte

	ctx    context.Context
	cancel context.CancelFunc

	closeOnce sync.Once
}

func newAgentConn(parent context.Context, id string, dev *model.Device, c *websocket.Conn) *AgentConn {
	ctx, cancel := context.WithCancel(parent)
	return &AgentConn{id: id, dev: dev, ws: c, send: make(chan []byte, sendBuffer), ctx: ctx, cancel: cancel}
}

// Ack — batch writer chaqiradi: hodisalar DB'ga yozildi.
func (c *AgentConn) Ack(eventIDs []string) {
	if data, err := protocol.Encode(protocol.Ack{EventIDs: eventIDs}); err == nil {
		c.enqueue(data)
	}
}

// SendCommand — imzolangan buyruqni yuboradi.
func (c *AgentConn) SendCommand(signed string) {
	if data, err := protocol.Encode(protocol.Command{Signed: signed}); err == nil {
		c.enqueue(data)
	}
}

// enqueue — xabarni yozish navbatiga qo'yadi. Navbat to'la bo'lsa (agent o'qimayapti yoki
// tarmoq juda sekin) ulanish yopiladi: agent qayta ulanadi va ack kelmagan hodisalarni qayta yuboradi.
func (c *AgentConn) enqueue(data []byte) {
	select {
	case c.send <- data:
	case <-c.ctx.Done():
	default:
		c.Close(websocket.StatusPolicyViolation, "slow consumer")
	}
}

// writeLoop — WebSocket'ga yozadigan yagona goroutine.
func (c *AgentConn) writeLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case data := <-c.send:
			ctx, cancel := context.WithTimeout(c.ctx, writeTimeout)
			err := c.ws.Write(ctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

// Close — close frame yuborib ulanishni yopadi (bir necha marta chaqirilsa ham xavfsiz).
// Close handshake'ni kutish o'qish goroutine'ini to'xtatmasligi uchun alohida goroutine'da.
func (c *AgentConn) Close(code websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		go func() {
			_ = c.ws.Close(code, reason)
			c.cancel()
		}()
	})
}

// ---------------------------------------------------------------- menejer

// Manager — shu instance'dagi ulanishlar ro'yxati: device_id -> ulanish.
// Bitta kompyuterdan ikkinchi ulanish kelsa, eskisi yopiladi.
type Manager struct {
	mu    sync.RWMutex
	conns map[string]*AgentConn
}

func NewManager() *Manager { return &Manager{conns: make(map[string]*AgentConn)} }

// Register — yangi ulanishni qo'shadi; shu kompyuterning eski ulanishini qaytaradi (bo'lsa).
func (m *Manager) Register(c *AgentConn) (old *AgentConn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old = m.conns[c.dev.ID]
	m.conns[c.dev.ID] = c
	return old
}

// Unregister — ulanishni olib tashlaydi, agar u hali joriy bo'lsa. false — uni yangisi almashtirgan.
func (m *Manager) Unregister(c *AgentConn) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conns[c.dev.ID] != c {
		return false
	}
	delete(m.conns, c.dev.ID)
	return true
}

func (m *Manager) Get(deviceID string) *AgentConn {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.conns[deviceID]
}

func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.conns)
}

// CloseAll — graceful shutdown: barcha ulanishlarni yopadi.
func (m *Manager) CloseAll(code websocket.StatusCode, reason string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, c := range m.conns {
		c.Close(code, reason)
	}
}
