// Package protocol — agent va server o'rtasidagi umumiy til.
//
// Agent ham, server ham shu paketni import qiladi: xabar turlari, JSON formati,
// hodisa ID'lari (ULID) va Ed25519 imzolari ikki tomonda BIR XIL struct'lar bilan
// ifodalanadi. Shuning uchun "agent bir narsa yuboradi, server boshqa narsa kutadi"
// degan nomuvofiqlik bo'lmaydi.
//
// Transport: bitta domen ustidagi WebSocket (WSS) — wss://<domen>/ws/agent.
// Har bir WebSocket matn xabari — bitta JSON obyekt, `type` maydoni bilan:
//
//	Agent -> Server: auth, heartbeat, event, inventory, hw_alert
//	Server -> Agent: auth_ok, ack, command
//
// To'liq tavsif: docs/protocol.md.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Xabar turlari (`type` maydoni).
const (
	TypeAuth      = "auth"      // agent -> server: birinchi xabar (device_id + token)
	TypeAuthOK    = "auth_ok"   // server -> agent: token qabul qilindi
	TypeHeartbeat = "heartbeat" // agent -> server: "tirikman"
	TypeEvent     = "event"     // agent -> server: hodisa (on/off, uptime, app_usage ...)
	TypeInventory = "inventory" // agent -> server: hardware va/yoki dasturlar ro'yxati
	TypeHWAlert   = "hw_alert"  // agent -> server: komponent o'zgardi yoki yo'qoldi
	TypeAck       = "ack"       // server -> agent: shu event_id'lar DB'ga yozildi
	TypeCommand   = "command"   // server -> agent: imzolangan buyruq
)

// WebSocket yopilish kodlari va sabablari.
const (
	// Server yopadi:
	CloseAuthFailed  = 4401 // token noto'g'ri yoki kompyuter o'chirilgan — agent uzoqroq kutadi
	CloseAuthTimeout = 4408 // birinchi xabar (auth) belgilangan vaqtda kelmadi
	CloseReplaced    = 4409 // shu kompyuter yangi ulanish ochdi — eskisi yopiladi

	// Agent yopadi (standart 1000 kodi bilan, sabab matnida):
	CloseReasonShutdown  = "shutdown"   // kompyuter o'chyapti -> server "offline" deb yozadi
	CloseReasonSleep     = "sleep"      // kompyuter uyquga ketyapti -> server "offline" (sababi: uyqu)
	CloseReasonAgentStop = "agent_stop" // faqat agent to'xtadi -> "no_connection"
)

// Cheklovlar (ikki tomon ham bir xil qiymatni ishlatadi).
const (
	MaxMessageBytes  = 4 << 20          // eng katta xabar — dasturlar ro'yxati (inventory)
	AuthTimeout      = 10 * time.Second // ulangandan keyin auth shu vaqt ichida kelishi kerak
	ReadTimeout      = 90 * time.Second // shuncha vaqt hech qanday xabar kelmasa — ulanish o'lik
	MinHeartbeat     = 30 * time.Second // heartbeat intervali 30–60 s (ReadTimeout'dan kichik!)
	MaxHeartbeat     = 60 * time.Second
	PingInterval     = 30 * time.Second // ping/pong: "yarim ochiq" TCP ulanishni aniqlash
	MaxEventsPerAck  = 5000
	MaxSoftwareItems = 10000
	MaxHardwareItems = 200
)

// Message — barcha xabar turlari shu interfeysni bajaradi.
type Message interface {
	MessageType() string
}

// Buffered — agent lokal buferda saqlaydigan va server `ack` qilishi kerak bo'lgan xabarlar.
type Buffered interface {
	Message
	ID() string
}

// ---------------------------------------------------------------- agent -> server

// Auth — ulanishdagi birinchi xabar. Token URL yoki query'da UZATILMAYDI.
type Auth struct {
	Type     string `json:"type"`
	DeviceID string `json:"device_id"`
	Token    string `json:"token"`
	Version  string `json:"version"` // agent versiyasi
}

// Heartbeat — har 30–60 soniyada. Server faqat Redis'ga yozadi (DB'ga emas).
type Heartbeat struct {
	Type string    `json:"type"`
	TS   time.Time `json:"ts"`
}

// Event — vaqt bo'yicha hodisa. Payload turi Kind'ga bog'liq (pastdagi *Payload struct'lari).
type Event struct {
	Type    string          `json:"type"`
	EventID string          `json:"event_id"` // ULID, agentda yaratiladi
	Kind    string          `json:"kind"`
	TS      time.Time       `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

// Inventory — to'liq ro'yxat (snapshot). Hardware va Software'dan biri yoki ikkalasi bo'ladi.
type Inventory struct {
	Type     string              `json:"type"`
	EventID  string              `json:"event_id"`
	TS       time.Time           `json:"ts"`
	Hardware []HardwareComponent `json:"hardware,omitempty"`
	Software *SoftwareList       `json:"software,omitempty"`
	// Peripherals — ulangan tashqi qurilmalar (agent 1.2+). Eski server bu maydonni e'tiborsiz qoldiradi.
	Peripherals *PeripheralList `json:"peripherals,omitempty"`
	// Caps — agent nimalarni tekshira oladi (HardwareCaps). Masalan "camera" bo'lmasa, ro'yxatda
	// kamera yo'qligi "kamera yo'q" degani emas — agent eski, kamerani umuman tekshirmaydi.
	Caps []string `json:"caps,omitempty"`
}

// HWAlert — komponent almashtirildi / olib qo'yildi / qo'shildi.
type HWAlert struct {
	Type    string             `json:"type"`
	EventID string             `json:"event_id"`
	TS      time.Time          `json:"ts"`
	Change  string             `json:"change"` // replaced | removed | added
	Kind    string             `json:"kind"`   // cpu | ram | disk ...
	Old     *HardwareComponent `json:"old,omitempty"`
	New     *HardwareComponent `json:"new,omitempty"`
}

// ---------------------------------------------------------------- server -> agent

// AuthOK — token qabul qilindi; agent shundan keyin buferni yubora boshlaydi.
type AuthOK struct {
	Type string `json:"type"`
}

// Ack — shu hodisalar DB'ga yozildi, agent ularni buferdan o'chirishi mumkin.
type Ack struct {
	Type     string   `json:"type"`
	EventIDs []string `json:"event_ids"`
}

// Command — server imzolagan buyruq. Signed = base64url(payload) + "." + base64url(imzo),
// payload — CommandPayload JSON'i (sign.go). Agent imzoni tekshirmaguncha bajarmaydi.
type Command struct {
	Type   string `json:"type"`
	Signed string `json:"signed"`
}

func (Auth) MessageType() string      { return TypeAuth }
func (Heartbeat) MessageType() string { return TypeHeartbeat }
func (Event) MessageType() string     { return TypeEvent }
func (Inventory) MessageType() string { return TypeInventory }
func (HWAlert) MessageType() string   { return TypeHWAlert }
func (AuthOK) MessageType() string    { return TypeAuthOK }
func (Ack) MessageType() string       { return TypeAck }
func (Command) MessageType() string   { return TypeCommand }

func (e Event) ID() string     { return e.EventID }
func (i Inventory) ID() string { return i.EventID }
func (h HWAlert) ID() string   { return h.EventID }

// ---------------------------------------------------------------- kodlash

// Encode — xabarni JSON qiladi va `type` maydonini o'zi to'ldiradi.
func Encode(m Message) ([]byte, error) {
	switch v := m.(type) {
	case Auth:
		v.Type = TypeAuth
		return json.Marshal(v)
	case Heartbeat:
		v.Type = TypeHeartbeat
		return json.Marshal(v)
	case Event:
		v.Type = TypeEvent
		return json.Marshal(v)
	case Inventory:
		v.Type = TypeInventory
		return json.Marshal(v)
	case HWAlert:
		v.Type = TypeHWAlert
		return json.Marshal(v)
	case AuthOK:
		v.Type = TypeAuthOK
		return json.Marshal(v)
	case Ack:
		v.Type = TypeAck
		return json.Marshal(v)
	case Command:
		v.Type = TypeCommand
		return json.Marshal(v)
	}
	return nil, fmt.Errorf("noma'lum xabar turi: %T", m)
}

// ErrUnknownType — `type` maydoni tanish emas (masalan, yangi agent eski serverga ulangan).
var ErrUnknownType = errors.New("noma'lum xabar turi")

// Decode — JSON'ni `type` bo'yicha mos struct'ga o'giradi.
func Decode(data []byte) (Message, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("JSON emas: %w", err)
	}
	var (
		m   Message
		err error
	)
	switch head.Type {
	case TypeAuth:
		var v Auth
		err = json.Unmarshal(data, &v)
		m = v
	case TypeHeartbeat:
		var v Heartbeat
		err = json.Unmarshal(data, &v)
		m = v
	case TypeEvent:
		var v Event
		err = json.Unmarshal(data, &v)
		m = v
	case TypeInventory:
		var v Inventory
		err = json.Unmarshal(data, &v)
		m = v
	case TypeHWAlert:
		var v HWAlert
		err = json.Unmarshal(data, &v)
		m = v
	case TypeAuthOK:
		var v AuthOK
		err = json.Unmarshal(data, &v)
		m = v
	case TypeAck:
		var v Ack
		err = json.Unmarshal(data, &v)
		m = v
	case TypeCommand:
		var v Command
		err = json.Unmarshal(data, &v)
		m = v
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, head.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", head.Type, err)
	}
	return m, nil
}
