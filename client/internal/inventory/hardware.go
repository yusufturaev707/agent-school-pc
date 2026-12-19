// Package inventory — hardware komponentlari va o'rnatilgan dasturlar ro'yxati.
package inventory

import (
	"context"
	"sort"
	"strings"
)

// Komponent turlari (backend'dagi HardwareComponent.kind bilan bir xil)
const (
	KindCPU         = "cpu"
	KindMotherboard = "motherboard"
	KindRAM         = "ram"
	KindDisk        = "disk"
	KindGPU         = "gpu"
	KindNIC         = "nic"
)

// Component — bitta hardware qismi.
type Component struct {
	Kind          string `json:"kind"`
	Serial        string `json:"serial"`
	Model         string `json:"model"`
	Vendor        string `json:"vendor"`
	Slot          string `json:"slot"`
	CapacityBytes uint64 `json:"capacity_bytes,omitempty"`
}

// Key — komponentni tanish kaliti. Serial bo'lmasa (ba'zi GPU/CPU) — model + slot.
// Backend'dagi component_key() bilan bir xil mantiq.
func (c Component) Key() string {
	if c.Serial != "" {
		return c.Kind + ":" + c.Serial
	}
	return c.Kind + ":" + c.Model + "|" + c.Slot
}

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

// Change — baseline bilan solishtirganda topilgan o'zgarish.
type Change struct {
	Change string     `json:"change"` // removed | added | replaced
	Kind   string     `json:"kind"`
	Old    *Component `json:"old,omitempty"`
	New    *Component `json:"new,omitempty"`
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
	for _, kind := range []string{KindMotherboard, KindCPU, KindRAM, KindDisk, KindGPU, KindNIC} {
		r, a := sorted(removed[kind]), sorted(added[kind])
		n := min(len(r), len(a))
		for i := 0; i < n; i++ {
			changes = append(changes, Change{Change: "replaced", Kind: kind, Old: &r[i], New: &a[i]})
		}
		for i := n; i < len(r); i++ {
			changes = append(changes, Change{Change: "removed", Kind: kind, Old: &r[i]})
		}
		for i := n; i < len(a); i++ {
			changes = append(changes, Change{Change: "added", Kind: kind, New: &a[i]})
		}
	}
	return changes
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
