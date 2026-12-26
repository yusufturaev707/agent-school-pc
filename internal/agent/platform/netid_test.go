package platform

import (
	"net"
	"testing"
)

func TestNormalizeUUID(t *testing.T) {
	cases := map[string]string{
		"{4c4c4544-0042-3510-8051-b4c04f4d4e32}":  "4C4C4544-0042-3510-8051-B4C04F4D4E32",
		" 4C4C4544-0042-3510-8051-B4C04F4D4E32\n": "4C4C4544-0042-3510-8051-B4C04F4D4E32",
		"00000000-0000-0000-0000-000000000000":    "",
		"FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF":    "",
		"03000200-0400-0500-0006-000700080009":    "",
		"Not Settable":                            "",
		"":                                        "",
	}
	for in, want := range cases {
		if got := normalizeUUID(in); got != want {
			t.Errorf("normalizeUUID(%q) = %q, want %q", in, got, want)
		}
	}
	if got := uuidFromHex("b08dfa6083e7567a1921a715000001fb\n"); got != "B08DFA60-83E7-567A-1921-A715000001FB" {
		t.Errorf("uuidFromHex = %q", got)
	}
}

func TestFormatMAC(t *testing.T) {
	if got := FormatMAC(net.HardwareAddr{0xa4, 0xbb, 0x6d, 0x01, 0x02, 0x0f}); got != "A4:BB:6D:01:02:0F" {
		t.Errorf("FormatMAC = %q", got)
	}
	if FormatMAC(net.HardwareAddr{0, 0, 0, 0, 0, 0}) != "" || FormatMAC(nil) != "" {
		t.Error("nol MAC bo'sh bo'lishi kerak")
	}
}
