// Package events — serverga yuboriladigan hodisalar formati va ularni buferga yozuvchi Emitter.
//
// Protokol backend'dagi app/ingest/models.py bilan bir xil bo'lishi shart.
package events

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"time"

	"schoolagent/internal/buffer"
)

// Hodisa turlari
const (
	TypePower            = "power"             // {"kind": "boot|shutdown|sleep|wake|agent_start|agent_stop|unclean_shutdown"}
	TypeUptime           = "uptime"            // {"start", "end"} — 5 daqiqalik bo'lak
	TypeAppUsage         = "app_usage"         // {"app", "path", "start", "end", "seconds"}
	TypeHardwareSnapshot = "hardware_snapshot" // {"components": [...]}
	TypeHardwareAlert    = "hardware_alert"    // {"change", "kind", "old", "new"}
	TypeTamper           = "tamper"            // {"what", "detail"}
	TypeSoftwareSnapshot = "software_snapshot" // {"hash", "items": [...]}
	TypeAgentStatus      = "agent_status"      // {"agent_version", "os_version", "hostname"}
	TypeAgentLog         = "agent_log"         // {"level", "msg", "attrs"}
	TypeUpdateStatus     = "update_status"     // {"from_version", "to_version", "result", "reason"}
)

// Event — bitta hodisa. ID agentda yaratiladi: server dublikatni shu orqali taniydi.
type Event struct {
	ID   string    `json:"id"`
	Type string    `json:"type"`
	TS   time.Time `json:"ts"`
	Data any       `json:"data"`
}

// New yangi hodisa yaratadi (vaqt — hozir, UTC).
func New(typ string, data any) Event {
	return Event{ID: newUUID(), Type: typ, TS: time.Now().UTC(), Data: data}
}

// priority — buferda qaysi hodisa oxirigacha saqlanishi kerakligi.
func priority(typ string) buffer.Priority {
	switch typ {
	case TypePower, TypeUptime, TypeHardwareSnapshot, TypeHardwareAlert, TypeTamper, TypeUpdateStatus:
		return buffer.Critical
	case TypeAgentLog:
		return buffer.Low
	default:
		return buffer.Normal
	}
}

// Emitter hodisalarni lokal buferga yozadi. MQTT client ularni keyin o'zi yuboradi.
type Emitter struct {
	Buffer *buffer.Store
	Log    *slog.Logger
}

// Emit — "yuborib yubor va unut". Xato bo'lsa faqat WARN log (ERROR emas:
// ERROR loglar ham buferga yoziladi — cheksiz rekursiya bo'lmasin).
func (e *Emitter) Emit(typ string, data any) {
	e.EmitAt(typ, time.Now().UTC(), data)
}

// EmitAt — hodisa vaqti hozir emas bo'lsa (masalan "oxirgi marta tirik edi" vaqti).
func (e *Emitter) EmitAt(typ string, ts time.Time, data any) {
	ev := Event{ID: newUUID(), Type: typ, TS: ts.UTC(), Data: data}
	payload, err := json.Marshal(ev)
	if err != nil {
		e.Log.Warn("hodisani JSON qilib bo'lmadi", "type", typ, "err", err)
		return
	}
	if err := e.Buffer.Append(priority(typ), ev.TS, payload); err != nil {
		e.Log.Warn("buferga yozib bo'lmadi", "type", typ, "err", err)
	}
}

// newUUID — tasodifiy UUID v4 (tashqi kutubxonasiz).
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // versiya 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 varianti
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// NewID — boshqa paketlar uchun (batch ID, sessiya ID).
func NewID() string { return newUUID() }
