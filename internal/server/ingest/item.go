// Package ingest — agentdan kelgan hodisalarni tekshirish va PostgreSQL'ga paketlab yozish.
//
// Ishonchli yetkazish zanjiri:
//
//	agent: hodisa -> lokal bufer (event_id = ULID) -> WebSocket
//	server: tekshirish -> Writer navbati -> COPY (paket) -> COMMIT -> ack(event_id'lar)
//	agent: ack kelgach buferdan o'chiradi; ack kelmasa qayta yuboradi
//
// Qayta yuborilgan hodisa DB'da dublikat bo'lmaydi: har jadvalda (event_id, time) unikal
// va INSERT ... ON CONFLICT DO NOTHING ishlatiladi.
package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/yusufturaev707/agent-school-pc/internal/server/model"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Acker — ulanish: yozilgan hodisalar ID'larini agentga qaytaradi.
type Acker interface {
	Ack(eventIDs []string)
}

// Item — tekshirilgan, yozishga tayyor bitta hodisa. Payload maydonlaridan faqat bittasi to'ldirilgan.
type Item struct {
	Dev     *model.Device
	EventID string      // agent yuborgan matn (ack shu bilan qaytadi)
	UUID    pgtype.UUID // ULID'ning 16 bayti (DB'da UUID ustuni)
	TS      time.Time
	Acker   Acker

	Power        *protocol.PowerPayload
	Uptime       *protocol.UptimePayload
	AppUsage     *protocol.AppUsagePayload
	Tamper       *protocol.TamperPayload
	AgentStatus  *protocol.AgentStatusPayload
	AgentLog     *protocol.AgentLogPayload
	UpdateStatus *protocol.UpdateStatusPayload
	Inventory    *protocol.Inventory
	HWAlert      *protocol.HWAlert
}

// Agent soati noto'g'ri bo'lishi mumkin (maktab kompyuterlarida BIOS batareyasi o'tirib qolgan).
// Juda eski yoki kelajakdagi vaqtli hodisalar statistikani buzmasligi uchun qabul qilinmaydi.
const (
	maxPast   = 400 * 24 * time.Hour
	maxFuture = 24 * time.Hour
	maxAppSec = 24 * 60 * 60
)

// ErrInvalid — hodisa formati noto'g'ri. Bunday hodisa ack qilinadi va tashlab yuboriladi
// (aks holda agent uni abadiy qayta yuboraveradi).
var ErrInvalid = errors.New("hodisa noto'g'ri")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func newItem(dev *model.Device, eventID string, ts time.Time, now time.Time) (Item, error) {
	raw, err := protocol.ParseULID(eventID)
	if err != nil {
		return Item{}, invalid("event_id: %v", err)
	}
	if ts.IsZero() || ts.Before(now.Add(-maxPast)) || ts.After(now.Add(maxFuture)) {
		return Item{}, invalid("vaqt chegaradan tashqarida: %s", ts)
	}
	return Item{Dev: dev, EventID: eventID, UUID: pgtype.UUID{Bytes: raw, Valid: true}, TS: ts}, nil
}

// FromEvent — `event` xabarini tekshiradi va Item'ga aylantiradi.
func FromEvent(dev *model.Device, e *protocol.Event, now time.Time) (Item, error) {
	it, err := newItem(dev, e.EventID, e.TS, now)
	if err != nil {
		return it, err
	}
	switch e.Kind {
	case protocol.KindPower:
		it.Power = new(protocol.PowerPayload)
		err = decode(e.Payload, it.Power)
		if err == nil && it.Power.Kind == "" {
			err = invalid("power.kind bo'sh")
		}
	case protocol.KindUptime:
		it.Uptime = new(protocol.UptimePayload)
		if err = decode(e.Payload, it.Uptime); err == nil {
			d := it.Uptime.End.Sub(it.Uptime.Start)
			if d < 0 || d > protocol.MaxUptimeSlice {
				err = invalid("uptime bo'lagi 0..5 daqiqa bo'lishi kerak: %s", d)
			}
		}
	case protocol.KindAppUsage:
		it.AppUsage = new(protocol.AppUsagePayload)
		if err = decode(e.Payload, it.AppUsage); err == nil {
			a := it.AppUsage
			if a.App == "" || a.End.Before(a.Start) || a.Seconds < 0 || a.Seconds > maxAppSec {
				err = invalid("app_usage qiymatlari noto'g'ri")
			}
		}
	case protocol.KindTamper:
		it.Tamper = new(protocol.TamperPayload)
		err = decode(e.Payload, it.Tamper)
	case protocol.KindAgentStatus:
		it.AgentStatus = new(protocol.AgentStatusPayload)
		err = decode(e.Payload, it.AgentStatus)
	case protocol.KindAgentLog:
		it.AgentLog = new(protocol.AgentLogPayload)
		err = decode(e.Payload, it.AgentLog)
	case protocol.KindUpdateStatus:
		it.UpdateStatus = new(protocol.UpdateStatusPayload)
		err = decode(e.Payload, it.UpdateStatus)
	default:
		// Yangi agent + eski server holati: noma'lum tur ack qilinadi va tashlab yuboriladi
		err = invalid("noma'lum hodisa turi %q", e.Kind)
	}
	return it, err
}

// FromInventory — `inventory` xabari (hardware va/yoki dasturlar ro'yxati).
func FromInventory(dev *model.Device, m *protocol.Inventory, now time.Time) (Item, error) {
	it, err := newItem(dev, m.EventID, m.TS, now)
	if err != nil {
		return it, err
	}
	if len(m.Hardware) > protocol.MaxHardwareItems || (m.Software != nil && len(m.Software.Items) > protocol.MaxSoftwareItems) {
		return it, invalid("inventar juda katta")
	}
	for _, c := range m.Hardware {
		if !protocol.ValidHWKind(c.Kind) {
			return it, invalid("noma'lum komponent turi %q", c.Kind)
		}
	}
	it.Inventory = m
	return it, nil
}

// FromHWAlert — `hw_alert` xabari (komponent almashtirildi / olib qo'yildi / qo'shildi).
func FromHWAlert(dev *model.Device, m *protocol.HWAlert, now time.Time) (Item, error) {
	it, err := newItem(dev, m.EventID, m.TS, now)
	if err != nil {
		return it, err
	}
	switch m.Change {
	case protocol.HWReplaced, protocol.HWRemoved, protocol.HWAdded:
	default:
		return it, invalid("noma'lum o'zgarish turi %q", m.Change)
	}
	it.HWAlert = m
	return it, nil
}

func decode(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return invalid("payload: %v", err)
	}
	return nil
}

// truncate — matnni ko'pi bilan n baytgacha qisqartiradi, UTF-8 belgini bo'lib yubormasdan
// (aks holda PostgreSQL "invalid byte sequence" xatosini beradi).
func truncate(s string, n int) string {
	if !utf8.ValidString(s) {
		s = string([]rune(s)) // noto'g'ri baytlar U+FFFD ga almashtiriladi
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
