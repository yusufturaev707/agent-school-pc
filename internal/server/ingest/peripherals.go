package ingest

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const maxPeripherals = 200

// CleanPeripherals — agentdan kelgan ro'yxatni tekshiradi: noma'lum tur -> "other", uzun matnlar
// qisqartiriladi, takrorlar olib tashlanadi. Ishonchsiz manba: bitta buzilgan yozuv butun suratni buzmasin.
func CleanPeripherals(items []protocol.Peripheral) []protocol.Peripheral {
	out := make([]protocol.Peripheral, 0, min(len(items), maxPeripherals))
	seen := map[string]bool{}
	for _, p := range items {
		if len(out) >= maxPeripherals {
			break
		}
		if !slices.Contains(protocol.PeripheralKinds, p.Kind) {
			p.Kind = protocol.PeriphOther
		}
		p.ID = truncate(strings.TrimSpace(p.ID), 200)
		p.Name = truncate(strings.TrimSpace(p.Name), 200)
		if p.ID == "" || p.Name == "" || seen[p.Key()] {
			continue
		}
		seen[p.Key()] = true
		p.Vendor = truncate(strings.TrimSpace(p.Vendor), 100)
		p.Serial = truncate(strings.TrimSpace(p.Serial), 100)
		p.Detail = truncate(strings.TrimSpace(p.Detail), 200)
		p.USBID = truncate(strings.TrimSpace(p.USBID), 9)
		switch p.Bus {
		case protocol.BusUSB, protocol.BusBluetooth, protocol.BusInternal, protocol.BusNetwork, protocol.BusDisplay:
		default:
			p.Bus = protocol.BusOther
		}
		out = append(out, p)
	}
	return out
}

// PeripheralChanges — oldingi holat (kalit -> hozir ulanganmi) va yangi surat: nima ulandi, nima uzildi.
func PeripheralChanges(old map[string]bool, current []protocol.Peripheral) (connected []protocol.Peripheral, disconnected []string) {
	now := make(map[string]bool, len(current))
	for _, p := range current {
		now[p.Key()] = true
		if !old[p.Key()] { // yangi qurilma yoki avval uzilgan edi
			connected = append(connected, p)
		}
	}
	for k, wasConnected := range old {
		if wasConnected && !now[k] {
			disconnected = append(disconnected, k)
		}
	}
	slices.Sort(disconnected)
	return connected, disconnected
}

// SavePeripherals — surat: ulanganlarni yangilaydi, yo'qolganlarni "uzildi" qiladi va tarixga yozadi.
// Birinchi surat (agent yangi o'rnatilgan/yangilangan) tarixga yozilmaydi: "hammasi hozir ulandi" yolg'on bo'lardi.
func SavePeripherals(ctx context.Context, q *db.Queries, deviceID pgtype.UUID, list *protocol.PeripheralList, seenAt time.Time) error {
	state, err := q.GetPeripheralsState(ctx, deviceID)
	if err != nil {
		return err
	}
	if state.PeripheralsAt != nil && seenAt.Before(*state.PeripheralsAt) {
		return nil // buferda qolib ketgan eski surat — yangisidan keyin keldi
	}
	hash := truncate(list.Hash, 128)
	if state.PeripheralsHash != nil && *state.PeripheralsHash == hash && hash != "" {
		return q.SetPeripheralsState(ctx, db.SetPeripheralsStateParams{ID: deviceID, Hash: hash, SeenAt: seenAt})
	}
	items := CleanPeripherals(list.Items)

	rows, err := q.ListPeripheralKeys(ctx, deviceID)
	if err != nil {
		return err
	}
	old := make(map[string]bool, len(rows))
	for _, r := range rows {
		old[r.Key] = r.Connected
	}
	connected, disconnected := PeripheralChanges(old, items)

	for _, p := range items {
		row := db.UpsertPeripheralParams{
			DeviceID: deviceID, Key: p.Key(), Kind: p.Kind, Name: p.Name, Vendor: p.Vendor, Serial: p.Serial,
			Bus: p.Bus, UsbID: p.USBID, Detail: p.Detail, SeenAt: seenAt,
		}
		if p.CapacityBytes > 0 && p.CapacityBytes < 1<<60 {
			c := int64(p.CapacityBytes)
			row.CapacityBytes = &c
		}
		if err := q.UpsertPeripheral(ctx, row); err != nil {
			return err
		}
	}
	for _, k := range disconnected {
		if err := q.DisconnectPeripheral(ctx, db.DisconnectPeripheralParams{DeviceID: deviceID, Key: k, SeenAt: &seenAt}); err != nil {
			return err
		}
	}

	if state.PeripheralsAt != nil { // birinchi surat emas — tarixga yozamiz
		names := make(map[string]protocol.Peripheral, len(items))
		for _, p := range items {
			names[p.Key()] = p
		}
		var events []db.InsertPeripheralEventsParams
		for _, p := range connected {
			events = append(events, db.InsertPeripheralEventsParams{DeviceID: deviceID, Time: seenAt, Key: p.Key(), Kind: p.Kind, Name: p.Name, Action: "connected"})
		}
		if len(disconnected) > 0 {
			all, err := q.ListPeripherals(ctx, deviceID)
			if err != nil {
				return err
			}
			byKey := make(map[string]db.ListPeripheralsRow, len(all))
			for _, r := range all {
				byKey[r.Key] = r
			}
			for _, k := range disconnected {
				r := byKey[k]
				kind, _, _ := strings.Cut(k, ":")
				name := r.Name
				if name == "" {
					name = k
				}
				events = append(events, db.InsertPeripheralEventsParams{DeviceID: deviceID, Time: seenAt, Key: k, Kind: kind, Name: name, Action: "disconnected"})
			}
		}
		if len(events) > 0 {
			if _, err := q.InsertPeripheralEvents(ctx, events); err != nil {
				return err
			}
		}
	}
	return q.SetPeripheralsState(ctx, db.SetPeripheralsStateParams{ID: deviceID, Hash: hash, SeenAt: seenAt})
}
