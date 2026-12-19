package inventory

import "testing"

func TestDiffDetectsReplacedRemovedAdded(t *testing.T) {
	base := []Component{
		{Kind: KindRAM, Serial: "RAM-A", Slot: "DIMM0"},
		{Kind: KindRAM, Serial: "RAM-B", Slot: "DIMM1"},
		{Kind: KindDisk, Serial: "DISK-1"},
		{Kind: KindMotherboard, Serial: "MB-1"},
	}
	cur := []Component{
		{Kind: KindRAM, Serial: "RAM-A", Slot: "DIMM0"},
		{Kind: KindRAM, Serial: "RAM-X", Slot: "DIMM1"}, // RAM-B almashtirilgan
		// DISK-1 olib qo'yilgan
		{Kind: KindMotherboard, Serial: "MB-1"},
		{Kind: KindGPU, Model: "GeForce", Slot: "PCI1"}, // yangi GPU
	}

	got := map[string]string{}
	for _, c := range Diff(base, cur) {
		got[c.Kind] = c.Change
	}
	want := map[string]string{KindRAM: "replaced", KindDisk: "removed", KindGPU: "added"}
	if len(got) != len(want) {
		t.Fatalf("kutilgan %v, keldi %v", want, got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: kutilgan %s, keldi %s", k, v, got[k])
		}
	}
}

func TestNoChangesWhenIdentical(t *testing.T) {
	list := []Component{{Kind: KindCPU, Model: "i5", Slot: "CPU0"}}
	if d := Diff(list, list); len(d) != 0 {
		t.Fatalf("o'zgarish bo'lmasligi kerak edi: %+v", d)
	}
}

func TestPlaceholderSerialIsIgnored(t *testing.T) {
	if cleanSerial(" To be filled by O.E.M. ") != "" {
		t.Fatal("placeholder serial tozalanmadi")
	}
}

func TestEqualAndMemoryType(t *testing.T) {
	a := []Component{{Kind: KindRAM, Serial: "R1", CapacityBytes: 8 << 30}}
	b := []Component{{Kind: KindRAM, Serial: "R1", CapacityBytes: 8 << 30, Type: "DDR4"}}
	if Equal(a, b) {
		t.Error("turi farq qiladi — Equal false bo'lishi kerak")
	}
	if len(Diff(a, b)) != 0 {
		t.Error("faqat turi qo'shilgan — bu almashtirish emas, ogohlantirish bo'lmasligi kerak")
	}
	cam := append(append([]Component{}, b...), Component{Kind: KindCamera, Model: "HD Webcam", Slot: "USB1"})
	if len(Diff(b, cam)) != 0 {
		t.Error("kamera ulanishi ogohlantirish bermasligi kerak")
	}
	for in, want := range map[string]string{"DDR4": "DDR4", "ddr4 sdram": "DDR4", "LPDDR4X": "LPDDR4", "DDR5": "DDR5", "Unknown": "", "Other": "", "DRAM": ""} {
		if got := NormalizeMemoryType(in); got != want {
			t.Errorf("NormalizeMemoryType(%q) = %q; kutilgan %q", in, got, want)
		}
	}
	if MemoryTypeFromSMBIOS(26) != "DDR4" || MemoryTypeFromSMBIOS(34) != "DDR5" || MemoryTypeFromSMBIOS(24) != "DDR3" || MemoryTypeFromSMBIOS(0) != "" {
		t.Error("SMBIOS kodlari noto'g'ri")
	}
}
