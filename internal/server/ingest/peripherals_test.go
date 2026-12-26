package ingest

import (
	"strings"
	"testing"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestCleanPeripherals(t *testing.T) {
	in := []protocol.Peripheral{
		{ID: "{a}", Kind: protocol.PeriphMouse, Name: "MX Master 3", Bus: protocol.BusBluetooth},
		{ID: "{a}", Kind: protocol.PeriphMouse, Name: "takror"},     // takror kalit
		{ID: "{b}", Kind: "toaster", Name: "Noma'lum", Bus: "warp"}, // noma'lum tur va shina
		{ID: "", Kind: protocol.PeriphKeyboard, Name: "ID'siz"},     // tashlanadi
		{ID: "{c}", Kind: protocol.PeriphKeyboard, Name: "  "},      // nomsiz — tashlanadi
		{ID: "{d}", Kind: protocol.PeriphStorage, Name: strings.Repeat("x", 500), USBID: "0951:1666:extra"},
	}
	out := CleanPeripherals(in)
	if len(out) != 3 {
		t.Fatalf("natija %d ta: %+v", len(out), out)
	}
	if out[1].Kind != protocol.PeriphOther || out[1].Bus != protocol.BusOther {
		t.Errorf("noma'lum tur/shina: %+v", out[1])
	}
	if len(out[2].Name) != 200 || out[2].USBID != "0951:1666" {
		t.Errorf("qisqartirish: nom %d, usb %q", len(out[2].Name), out[2].USBID)
	}
	many := make([]protocol.Peripheral, 500)
	for i := range many {
		many[i] = protocol.Peripheral{ID: strings.Repeat("i", i%200+1) + string(rune('a'+i%26)), Kind: protocol.PeriphOther, Name: "x"}
	}
	if n := len(CleanPeripherals(many)); n > maxPeripherals {
		t.Errorf("chegara: %d", n)
	}
}

func TestPeripheralChanges(t *testing.T) {
	old := map[string]bool{
		"keyboard:{k}": true,  // hali ulangan
		"storage:{f}":  true,  // fleshka uzildi
		"camera:{c}":   false, // avval uzilgan, endi qayta ulandi
		"mouse:{m}":    false, // uzilgan, hozir ham yo'q — hodisa yo'q
	}
	current := []protocol.Peripheral{
		{ID: "{k}", Kind: protocol.PeriphKeyboard},
		{ID: "{c}", Kind: protocol.PeriphCamera},
		{ID: "{n}", Kind: protocol.PeriphStorage}, // yangi fleshka
	}
	conn, disc := PeripheralChanges(old, current)
	var keys []string
	for _, p := range conn {
		keys = append(keys, p.Key())
	}
	if strings.Join(keys, ",") != "camera:{c},storage:{n}" {
		t.Errorf("ulandi: %v", keys)
	}
	if strings.Join(disc, ",") != "storage:{f}" {
		t.Errorf("uzildi: %v", disc)
	}
}
