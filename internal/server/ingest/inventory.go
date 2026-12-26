package ingest

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/yusufturaev707/agent-school-pc/internal/server/hwprofile"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Hardware va dasturlar snapshot'larini saqlash. Enrollment (REST) ham, WebSocket
// orqali kelgan inventar ham shu funksiyalardan foydalanadi — mantiq bitta joyda.

// HardwareResult — snapshot natijasi.
type HardwareResult struct{ Added, Removed int }

// SaveHardware — joriy komponentlarni yangilaydi: yangilarini qo'shadi, yo'qolganlariga removed_at qo'yadi,
// so'ng kompyuterning uskuna profilini (device_hw_profile) qayta hisoblaydi.
// Komponent kaliti: kind + serial (serial bo'lmasa — model|slot), agentdagi Key() bilan bir xil.
// caps — agent imkoniyatlari (Inventory.Caps): "camera" bo'lmasa, kamera holati noma'lum qoladi.
func SaveHardware(ctx context.Context, tx db.DBTX, deviceID pgtype.UUID, components []protocol.HardwareComponent, seenAt time.Time, caps []string) (HardwareResult, error) {
	var res HardwareResult
	q := db.New(tx)
	existing, err := q.ListActiveComponents(ctx, deviceID)
	if err != nil {
		return res, err
	}
	type stored struct {
		id  int64
		typ string
	}
	existingByKey := make(map[string]stored, len(existing))
	for _, e := range existing {
		c := protocol.HardwareComponent{Kind: e.Kind, Serial: e.Serial, Model: e.Model, Slot: e.Slot}
		existingByKey[c.Key()] = stored{e.ID, e.Type}
	}

	current := make(map[string]bool, len(components))
	var touched []int64
	for _, c := range components {
		// DB'ga qanday yozilsa, kalit ham shundan hisoblanadi (aks holda har safar "yangi" bo'lib ko'rinadi)
		c.Serial = truncate(strings.TrimSpace(c.Serial), 256)
		c.Model, c.Vendor, c.Slot = truncate(c.Model, 256), truncate(c.Vendor, 256), truncate(c.Slot, 128)
		c.Type = truncate(strings.TrimSpace(c.Type), 32)
		key := c.Key()
		if current[key] {
			continue // bir xil komponent ikki marta kelgan
		}
		current[key] = true
		if e, ok := existingByKey[key]; ok {
			touched = append(touched, e.id)
			// Agent yangilanib turini ham aniqlay boshladi (yoki aniqroq bildi) — komponent o'sha, faqat turi yoziladi
			if c.Type != "" && c.Type != e.typ {
				if err := q.SetComponentType(ctx, db.SetComponentTypeParams{Type: c.Type, ID: e.id}); err != nil {
					return res, err
				}
			}
			continue
		}
		res.Added++
		var capacity *int64
		if c.CapacityBytes > 0 {
			v := int64(c.CapacityBytes)
			capacity = &v
		}
		if err := q.InsertComponent(ctx, db.InsertComponentParams{
			DeviceID: deviceID, Kind: c.Kind, Serial: c.Serial, Model: c.Model,
			Vendor: c.Vendor, Slot: c.Slot, CapacityBytes: capacity, Type: c.Type, SeenAt: seenAt,
		}); err != nil {
			return res, err
		}
	}
	if len(touched) > 0 {
		if err := q.TouchComponents(ctx, db.TouchComponentsParams{SeenAt: seenAt, Ids: touched}); err != nil {
			return res, err
		}
	}

	var removed []int64
	for key, e := range existingByKey {
		if !current[key] {
			removed = append(removed, e.id)
		}
	}
	if len(removed) > 0 {
		res.Removed = len(removed)
		if err := q.RemoveComponents(ctx, db.RemoveComponentsParams{RemovedAt: &seenAt, Ids: removed}); err != nil {
			return res, err
		}
	}
	if err := hwprofile.Refresh(ctx, tx, deviceID, slices.Contains(caps, protocol.CapCamera)); err != nil {
		return res, err
	}
	return res, nil
}

type softwareKey struct{ name, version string }

// SaveSoftware — o'rnatilgan dasturlar ro'yxatini to'liq almashtiradi va farqni tarixga yozadi.
func SaveSoftware(ctx context.Context, q *db.Queries, deviceID pgtype.UUID, list *protocol.SoftwareList, seenAt time.Time) error {
	oldRows, err := q.ListInstalledSoftwareKeys(ctx, deviceID)
	if err != nil {
		return err
	}
	old := make(map[softwareKey]bool, len(oldRows))
	for _, r := range oldRows {
		old[softwareKey{r.Name, r.Version}] = true
	}

	// Bir xil (name, version) ikki marta kelishi mumkin (32/64-bit registr) — dublikatni olib tashlaymiz
	unique := make(map[softwareKey]protocol.SoftwareItem, len(list.Items))
	var order []softwareKey
	for _, it := range list.Items {
		k := softwareKey{truncate(strings.TrimSpace(it.Name), 512), truncate(strings.TrimSpace(it.Version), 128)}
		if k.name == "" {
			continue
		}
		if _, dup := unique[k]; !dup {
			order = append(order, k)
		}
		unique[k] = it
	}

	// Birinchi snapshot (enrollment'dan keyin) — "o'rnatildi" tarixini to'ldirmaymiz
	if len(old) > 0 {
		var changes []db.InsertSoftwareChangesParams
		for _, k := range order {
			if !old[k] {
				changes = append(changes, db.InsertSoftwareChangesParams{DeviceID: deviceID, Change: "installed", Name: k.name, Version: k.version, DetectedAt: seenAt})
			}
		}
		for k := range old {
			if _, ok := unique[k]; !ok {
				changes = append(changes, db.InsertSoftwareChangesParams{DeviceID: deviceID, Change: "removed", Name: k.name, Version: k.version, DetectedAt: seenAt})
			}
		}
		if len(changes) > 0 {
			if _, err := q.InsertSoftwareChanges(ctx, changes); err != nil {
				return err
			}
		}
	}

	if err := q.DeleteInstalledSoftware(ctx, deviceID); err != nil {
		return err
	}
	rows := make([]db.InsertInstalledSoftwareParams, 0, len(order))
	for _, k := range order {
		it := unique[k]
		row := db.InsertInstalledSoftwareParams{
			DeviceID: deviceID, Name: k.name, Version: k.version,
			Publisher: truncate(it.Publisher, 256), InstalledOn: truncate(it.InstalledOn, 32),
			Location: truncate(it.Location, 512), Scope: softwareScope(it.Scope),
		}
		if protocol.ValidIconKey(it.IconKey) {
			row.IconKey = it.IconKey
		}
		if it.SizeBytes > 0 && it.SizeBytes < 1<<50 {
			size := int64(it.SizeBytes)
			row.SizeBytes = &size
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 {
		if _, err := q.InsertInstalledSoftware(ctx, rows); err != nil {
			return err
		}
	}
	hash := truncate(list.Hash, 128)
	return q.SetSoftwareHash(ctx, db.SetSoftwareHashParams{ID: deviceID, SoftwareHash: &hash})
}

func softwareScope(s string) string {
	if s == protocol.SoftwareMachine || s == protocol.SoftwareUser {
		return s
	}
	return ""
}
