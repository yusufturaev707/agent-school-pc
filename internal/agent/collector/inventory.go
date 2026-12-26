package collector

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/ipc"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	inventoryInterval = time.Hour
	firstInventory    = 2 * time.Minute // tizim yuklanayotganda kompyuterni og'irlashtirmaslik uchun
)

func (c *Collector) inventoryLoop(ctx context.Context) {
	timer := time.NewTimer(firstInventory)
	defer timer.Stop()
	for {
		force := false
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.inventoryNow:
			force = true
		}
		c.checkHardware(ctx, force)
		c.checkSoftware(ctx, force)
		timer.Reset(inventoryInterval)
	}
}

// hardware — Windows'da WMI oddiy huquq bilan ishlaydi. Linux/macOS'da serial raqamlar
// root talab qiladi — Collector'ning huquqini oshirish O'RNIGA Guardian'dan so'raymiz
// (spec 3.2: "faqat o'sha amal Guardian'ga tor buyruq sifatida qo'shiladi").
func (c *Collector) hardware(ctx context.Context) ([]inventory.Component, error) {
	if runtime.GOOS == "windows" {
		return inventory.CollectHardware(ctx)
	}
	var comps []inventory.Component
	resp, err := ipc.Call(ctx, ipc.GuardianEndpoint, ipc.Request{Cmd: ipc.CmdHardware}, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	return comps, json.Unmarshal(resp.Data, &comps)
}

// checkHardware — oxirgi ma'lum holat bilan solishtiradi; o'zgarish bo'lsa DARHOL ogohlantiradi.
func (c *Collector) checkHardware(ctx context.Context, force bool) {
	current, err := c.hardware(ctx)
	if err != nil {
		c.Log.Warn("hardware inventarida xato", "err", err)
	}
	if len(current) == 0 {
		return
	}

	lastPath := filepath.Join(c.Paths.StateDir, "hardware_last.json")
	last, ok := readJSON[[]inventory.Component](lastPath)
	if !ok {
		// Birinchi tekshiruv: enrollment paytidagi baseline bilan solishtiramiz
		last, ok = readJSON[[]inventory.Component](c.Paths.HardwareBaseline())
	}

	changes := inventory.Diff(last, current)
	if ok {
		for _, ch := range changes {
			c.Log.Warn("HARDWARE O'ZGARDI", "change", ch.Change, "kind", ch.Kind)
			c.emit.HWAlert(protocol.HWAlert{Change: ch.Change, Kind: ch.Kind, Old: ch.Old, New: ch.New})
		}
	}
	// Almashtirish bo'lmasa ham ro'yxat o'zgargan bo'lishi mumkin (RAM/disk turi, kamera) —
	// server filtrlari yangi ma'lumotni ko'rishi uchun inventar qayta yuboriladi.
	if len(changes) > 0 || force || !ok || !inventory.Equal(last, current) {
		c.emit.Inventory(current, nil)
		writeJSON(lastPath, current)
	}
}

func (c *Collector) checkSoftware(ctx context.Context, force bool) {
	list, err := inventory.CollectSoftware(ctx)
	if err != nil {
		c.Log.Warn("dasturlar ro'yxatini o'qib bo'lmadi", "err", err)
		return
	}
	if runtime.GOOS == "windows" {
		// Foydalanuvchi profillariga o'rnatilgan dasturlar (HKEY_USERS) — Guardian o'qiydi
		var user []inventory.Software
		if resp, err := ipc.Call(ctx, ipc.GuardianEndpoint, ipc.Request{Cmd: ipc.CmdUserSoftware}, time.Minute); err == nil {
			_ = json.Unmarshal(resp.Data, &user)
			list = append(list, userSoftwareDefaults(user)...)
		}
	}
	list = inventory.Normalize(list)
	hash := inventory.Hash(list)

	// Ikonka manbalari faqat agent ichida qoladi: yo'llarda foydalanuvchi nomi bor (C:\Users\Ali\...)
	src := map[string]string{}
	for i := range list {
		if list[i].IconKey != "" && list[i].IconSrc != "" {
			src[list[i].IconKey] = list[i].IconSrc
		}
		list[i].IconSrc = ""
	}
	c.setIconSources(src)

	hashPath := filepath.Join(c.Paths.StateDir, "software_hash")
	old, _ := os.ReadFile(hashPath)
	if string(old) == hash && !force {
		return
	}
	c.emit.Inventory(nil, &protocol.SoftwareList{Hash: hash, Items: list})
	_ = os.WriteFile(hashPath, []byte(hash), 0o640)
}

// userSoftwareDefaults — Guardian o'rnatuvchi bilangina yangilanadi (avtomatik yangilanmaydi):
// eski Guardian HKEY_USERS'dan faqat nom, versiya va sanani beradi. Ular baribir foydalanuvchi
// profilidagi dasturlar, ikonka kaliti esa nomdan tuziladi (panel brend belgisini topadi).
func userSoftwareDefaults(list []inventory.Software) []inventory.Software {
	for i := range list {
		if list[i].Scope == "" {
			list[i].Scope = protocol.SoftwareUser
		}
		if list[i].IconKey == "" {
			list[i].IconKey = protocol.IconKeyFor(list[i].Name, list[i].IconSrc)
		}
	}
	return list
}

func readJSON[T any](path string) (T, bool) {
	var v T
	data, err := os.ReadFile(path)
	if err != nil {
		return v, false
	}
	return v, json.Unmarshal(data, &v) == nil
}

func writeJSON(path string, v any) {
	data, _ := json.Marshal(v)
	_ = os.WriteFile(path, data, 0o640)
}
