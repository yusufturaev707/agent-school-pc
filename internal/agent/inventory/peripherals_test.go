package inventory

import (
	"testing"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestUSBIDs(t *testing.T) {
	cases := []struct{ in, vid, pid string }{
		{`USB\VID_046D&PID_C52B\6&1F2E3D&0&2`, "046D", "C52B"},
		{`HID\VID_046d&PID_c52b&MI_00\7&2AB`, "046D", "C52B"},
		{`HID\{00001124-0000-1000-8000-00805f9b34fb}_VID&0002046d_PID&b342&Col01\9&1`, "046D", "B342"},
		{`HID\{00001812-0000-1000-8000-00805f9b34fb}_Dev_VID&02046d_PID&b023_REV&0011_d1f0`, "046D", "B023"},
		{`ACPI\PNP0303\4&1B`, "", ""},
	}
	for _, c := range cases {
		if v, p := usbIDs(c.in); v != c.vid || p != c.pid {
			t.Errorf("usbIDs(%q) = %s:%s; kerak %s:%s", c.in, v, p, c.vid, c.pid)
		}
	}
}

func TestUSBStorageInfo(t *testing.T) {
	v, s := usbStorageInfo(`USBSTOR\DISK&VEN_KINGSTON&PROD_DATATRAVELER_3.0&REV_PMAP\E0D55EA573DCF450A9A70C6B&0`)
	if v != "KINGSTON" || s != "E0D55EA573DCF450A9A70C6B" {
		t.Errorf("Kingston: %q %q", v, s)
	}
	v, s = usbStorageInfo(`USBSTOR\DISK&VEN_GENERIC&PROD_FLASH_DISK&REV_8.07\7&2C4B1A&0&01&0`)
	if v != "" || s != "" { // "Generic" — brend emas; "7&2C4B1A&0&01" — Windows yasagan ID, seriya emas
		t.Errorf("Generic: %q %q", v, s)
	}
}

func TestParseEDID(t *testing.T) {
	b := make([]byte, 128)
	copy(b, []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00})
	b[8], b[9] = 0x4C, 0x2D // "SAM"
	b[10], b[11] = 0x9B, 0x0F
	b[17] = 31 // 2021
	b[21], b[22] = 60, 34
	name := []byte{0, 0, 0, 0xFC, 0, 'S', '2', '7', 'R', '3', '5', 'x', '\n', ' ', ' ', ' ', ' ', ' '}
	serial := []byte{0, 0, 0, 0xFF, 0, 'H', '4', 'Z', 'R', '1', '0', '2', '3', '4', '5', '\n', ' ', ' '}
	copy(b[72:], name)
	copy(b[90:], serial)
	e := parseEDID(b)
	if e.mfg != "SAM" || e.product != "0F9B" || e.name != "S27R35x" || e.serial != "H4ZR102345" || e.year != 2021 {
		t.Errorf("EDID: %+v", e)
	}
	if d := diagonalInches(e.wCM, e.hCM); d != 27 {
		t.Errorf("dioganal %v, kerak 27", d)
	}
	if got := monitorDetail(27, "HDMI", 2021); got != "27″ · HDMI · 2021" {
		t.Errorf("monitorDetail = %q", got)
	}
	if monitorVendorName("SAM") != "Samsung" || monitorVendorName("XYZ") != "XYZ" {
		t.Error("monitorVendorName")
	}
	if parseEDID([]byte{1, 2, 3}).mfg != "" {
		t.Error("qisqa EDID xato bermadi")
	}
}

func TestNormalizePeripherals(t *testing.T) {
	in := []Peripheral{
		// VGN qabul qilgichi: sichqoncha + "klaviatura" interfeysi -> faqat sichqoncha
		{ID: "{a}", Kind: protocol.PeriphKeyboard, Name: "Mouse 2.4G Receiver"},
		{ID: "{a}", Kind: protocol.PeriphMouse, Name: "Mouse 2.4G Receiver"},
		// Noaniq qabul qilgich — ikkalasi qoladi
		{ID: "{b}", Kind: protocol.PeriphKeyboard, Name: "ROG OMNI RECEIVER"},
		{ID: "{b}", Kind: protocol.PeriphMouse, Name: "ROG OMNI RECEIVER"},
		// Bir qurilmaning ikki funksiyasi: umumiy nom haqiqiy nom bilan almashadi
		{ID: "{c}", Kind: protocol.PeriphKeyboard, Name: "HID Keyboard Device"},
		{ID: "{c}", Kind: protocol.PeriphKeyboard, Name: "K120", Vendor: "Logitech"},
		{ID: "", Kind: protocol.PeriphMouse, Name: "ID'siz"}, // tashlanadi
		{ID: "{d}", Kind: protocol.PeriphCamera, Name: "  "}, // nom — tur nomi
	}
	out := NormalizePeripherals(in)
	got := map[string]string{}
	for _, p := range out {
		got[p.Key()] = p.Name + "|" + p.Vendor
	}
	want := map[string]string{
		"mouse:{a}": "Mouse 2.4G Receiver|", "keyboard:{b}": "ROG OMNI RECEIVER|", "mouse:{b}": "ROG OMNI RECEIVER|",
		"keyboard:{c}": "K120|Logitech", "camera:{d}": "Veb-kamera|",
	}
	if len(got) != len(want) {
		t.Fatalf("natija %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q; kerak %q", k, got[k], v)
		}
	}
	if PeripheralsHash(out) != PeripheralsHash(NormalizePeripherals(in)) {
		t.Error("xesh barqaror emas")
	}
}

func TestCleanDeviceName(t *testing.T) {
	cases := map[string]string{
		"Kingston DataTraveler 3.0 USB Device":     "Kingston DataTraveler 3.0",
		"Intel(R)  RealSense(TM) Camera":           "Intel RealSense Camera",
		"Samsung Portable SSD T5 SCSI Disk Device": "Samsung Portable SSD T5",
	}
	for in, want := range cases {
		if got := cleanDeviceName(in); got != want {
			t.Errorf("cleanDeviceName(%q) = %q", in, got)
		}
	}
	if !isGenericName("HID Keyboard Device") || !isGenericName("USB Input Device") || isGenericName("Arctis Nova 5X") {
		t.Error("isGenericName")
	}
}
