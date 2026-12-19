// Package inventory — hardware komponentlari va o'rnatilgan dasturlar ro'yxati.
package inventory

import (
	"context"
	"sort"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Komponent turlari — pkg/protocol bilan bir xil (server ham shu qiymatlarni kutadi).
const (
	KindCPU         = protocol.HWCPU
	KindMotherboard = protocol.HWMotherboard
	KindRAM         = protocol.HWRAM
	KindDisk        = protocol.HWDisk
	KindGPU         = protocol.HWGPU
	KindNIC         = protocol.HWNIC
	KindCamera      = protocol.HWCamera
)

// Component — bitta hardware qismi. Tanish kaliti (Key) protocol paketida:
// server ham aynan shu mantiq bilan solishtiradi.
type Component = protocol.HardwareComponent

// CollectHardware — joriy OS uchun hardware ro'yxati.
// Linux/macOS'da root huquqi kerak (dmidecode, serial raqamlar) — shuning uchun
// u yerda collector buni Guardian'dan so'raydi.
func CollectHardware(ctx context.Context) ([]Component, error) {
	comps, err := collectHardware(ctx)
	for i := range comps {
		comps[i].Serial = cleanSerial(comps[i].Serial)
		comps[i].Model = strings.TrimSpace(comps[i].Model)
		comps[i].Vendor = strings.TrimSpace(comps[i].Vendor)
		comps[i].Slot = strings.TrimSpace(comps[i].Slot)
		comps[i].Type = strings.TrimSpace(comps[i].Type)
	}
	sort.Slice(comps, func(i, j int) bool { return comps[i].Key() < comps[j].Key() })
	return comps, err
}

// Ishlab chiqaruvchilar serial o'rniga yozadigan "to'ldirgich" qiymatlar.
// Ular haqiqiy identifikator emas — bo'sh deb hisoblaymiz.
var placeholderSerials = map[string]bool{
	"": true, "0": true, "none": true, "n/a": true, "na": true, "unknown": true,
	"default string": true, "to be filled by o.e.m.": true, "not specified": true,
	"system serial number": true, "0000000000000000": true, "00000000": true,
	"serial number": true, "sernum0": true, "sernum1": true,
}

func cleanSerial(s string) string {
	s = strings.TrimSpace(strings.Trim(s, "\x00"))
	if placeholderSerials[strings.ToLower(s)] {
		return ""
	}
	return s
}

// Change — baseline bilan solishtirganda topilgan o'zgarish (serverga hw_alert bo'lib ketadi).
type Change struct {
	Change string // protocol.HWReplaced | HWRemoved | HWAdded
	Kind   string
	Old    *Component
	New    *Component
}

// Diff — baseline (o'rnatish paytidagi holat) va joriy holatni solishtiradi.
//
// Bir turdagi komponent ham yo'qolib, ham yangisi paydo bo'lsa — bu
// "almashtirildi" (replaced): masalan 8 GB RAM 4 GB ga almashtirilgan.
func Diff(baseline, current []Component) []Change {
	baseByKey := indexByKey(baseline)
	curByKey := indexByKey(current)

	removed := map[string][]Component{}
	added := map[string][]Component{}
	for k, c := range baseByKey {
		if _, ok := curByKey[k]; !ok {
			removed[c.Kind] = append(removed[c.Kind], c)
		}
	}
	for k, c := range curByKey {
		if _, ok := baseByKey[k]; !ok {
			added[c.Kind] = append(added[c.Kind], c)
		}
	}

	var changes []Change
	for _, kind := range protocol.HWKinds {
		r, a := sorted(removed[kind]), sorted(added[kind])
		n := min(len(r), len(a))
		for i := 0; i < n; i++ {
			changes = append(changes, Change{Change: protocol.HWReplaced, Kind: kind, Old: &r[i], New: &a[i]})
		}
		for i := n; i < len(r); i++ {
			changes = append(changes, Change{Change: protocol.HWRemoved, Kind: kind, Old: &r[i]})
		}
		for i := n; i < len(a); i++ {
			changes = append(changes, Change{Change: protocol.HWAdded, Kind: kind, New: &a[i]})
		}
	}
	return changes
}

// Equal — ikki ro'yxat to'liq bir xilmi (tartib, turi, hajmi ham). Diff faqat almashtirishni
// ko'radi; Equal=false bo'lsa — ogohlantirishsiz, faqat yangilangan inventar yuboriladi
// (masalan, agent yangilanib RAM/disk turini ham aniqlay boshladi yoki kamera ulandi).
func Equal(a, b []Component) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SMBIOS xotira turi kodlari (SMBIOS 3.x, 7.18.2) → nomi. Windows: Win32_PhysicalMemory.SMBIOSMemoryType.
var smbiosMemoryTypes = map[uint32]string{
	18: "DDR", 19: "DDR2", 20: "DDR", 21: "DDR2", 22: "DDR2", 24: "DDR3", 26: "DDR4",
	27: "LPDDR", 28: "LPDDR2", 29: "LPDDR3", 30: "LPDDR4", 34: "DDR5", 35: "LPDDR5",
}

// MemoryTypeFromSMBIOS — 26 → "DDR4"; noma'lum kod — "".
func MemoryTypeFromSMBIOS(code uint32) string { return smbiosMemoryTypes[code] }

// NormalizeMemoryType — "DDR4", "ddr4 sdram", "LPDDR4X" → standart nom; "Unknown", "Other", "RAM" → "".
func NormalizeMemoryType(s string) string {
	u := strings.ToUpper(strings.TrimSpace(s))
	for _, t := range []string{"LPDDR5", "LPDDR4", "LPDDR3", "LPDDR2", "DDR5", "DDR4", "DDR3", "DDR2"} {
		if strings.HasPrefix(u, t) {
			return t
		}
	}
	if strings.HasPrefix(u, "DDR") {
		return "DDR"
	}
	return ""
}

// diskTypeFromModel — tur aniqlanmagan bo'lsa model nomidan taxmin: "Samsung SSD 860 EVO" → SSD,
// "WDC PC SN530 NVMe" → NVMe. Aniq bo'lmasa — "" (HDD deb taxmin qilinmaydi).
func diskTypeFromModel(model string) string {
	u := strings.ToUpper(model)
	switch {
	case strings.Contains(u, "NVME"):
		return protocol.DiskNVMe
	case strings.Contains(u, "SSD") || strings.Contains(u, "SOLID STATE"):
		return protocol.DiskSSD
	}
	return ""
}

func indexByKey(list []Component) map[string]Component {
	m := make(map[string]Component, len(list))
	for _, c := range list {
		m[c.Key()] = c
	}
	return m
}

func sorted(list []Component) []Component {
	sort.Slice(list, func(i, j int) bool { return list[i].Slot+list[i].Key() < list[j].Slot+list[j].Key() })
	return list
}
