// Package events — hodisalarni lokal buferga yozuvchi Emitter.
//
// Buferga tayyor protokol xabari (pkg/protocol: event, inventory, hw_alert) JSON
// ko'rinishida yoziladi. WebSocket klient (wsclient) ularni o'zgartirmasdan yuboradi
// va server `ack` qilgandan keyingina buferdan o'chiradi.
package events

import (
	"log/slog"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// priority — bufer to'lganda qaysi hodisa oxirigacha saqlanishi kerakligi (spec 10.9).
func priority(kind string) buffer.Priority {
	switch kind {
	case protocol.KindPower, protocol.KindUptime, protocol.KindTamper, protocol.KindUpdateStatus:
		return buffer.Critical
	case protocol.KindAgentLog:
		return buffer.Low
	default:
		return buffer.Normal
	}
}

// Emitter hodisalarni lokal buferga yozadi.
//
// Xato bo'lsa faqat WARN log yoziladi (ERROR emas: ERROR loglarning o'zi ham
// buferga yoziladi — cheksiz rekursiya bo'lmasin).
type Emitter struct {
	Buffer *buffer.Store
	Log    *slog.Logger
}

// Emit — hodisa hozir sodir bo'ldi.
func (e *Emitter) Emit(kind string, payload any) {
	e.EmitAt(kind, time.Now(), payload)
}

// EmitAt — hodisa vaqti hozir emas bo'lsa (masalan, "oxirgi marta tirik edi" vaqti).
func (e *Emitter) EmitAt(kind string, ts time.Time, payload any) {
	ev, err := protocol.NewEvent(kind, ts, payload)
	if err != nil {
		e.Log.Warn("hodisani JSON qilib bo'lmadi", "kind", kind, "err", err)
		return
	}
	e.append(priority(kind), ev.TS, ev)
}

// Inventory — hardware va/yoki dasturlar ro'yxati (snapshot).
func (e *Emitter) Inventory(hw []protocol.HardwareComponent, sw *protocol.SoftwareList) {
	now := time.Now().UTC()
	inv := protocol.Inventory{EventID: protocol.NewULID(), TS: now, Hardware: hw, Software: sw}
	if hw != nil {
		inv.Caps = protocol.HardwareCaps
	}
	e.append(buffer.Critical, now, inv)
}

// Peripherals — ulangan tashqi qurilmalar surati.
func (e *Emitter) Peripherals(list *protocol.PeripheralList) {
	now := time.Now().UTC()
	inv := protocol.Inventory{EventID: protocol.NewULID(), TS: now, Peripherals: list, Caps: []string{protocol.CapPeripherals}}
	e.append(buffer.Critical, now, inv)
}

// HWAlert — komponent o'zgardi yoki yo'qoldi (darhol ogohlantirish).
func (e *Emitter) HWAlert(a protocol.HWAlert) {
	a.EventID = protocol.NewULID()
	a.TS = time.Now().UTC()
	e.append(buffer.Critical, a.TS, a)
}

func (e *Emitter) append(p buffer.Priority, ts time.Time, m protocol.Buffered) {
	data, err := protocol.Encode(m)
	if err != nil {
		e.Log.Warn("xabarni JSON qilib bo'lmadi", "type", m.MessageType(), "err", err)
		return
	}
	if err := e.Buffer.Append(p, ts, data); err != nil {
		e.Log.Warn("buferga yozib bo'lmadi", "type", m.MessageType(), "err", err)
	}
}
