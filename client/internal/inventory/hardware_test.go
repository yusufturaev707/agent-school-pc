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
