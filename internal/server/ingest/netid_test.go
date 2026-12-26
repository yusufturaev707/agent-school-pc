package ingest

import "testing"

func TestNetIDValidation(t *testing.T) {
	if got := validUUID("4c4c4544-0042-3510-8051-b4c04f4d4e32"); got != "4C4C4544-0042-3510-8051-B4C04F4D4E32" {
		t.Errorf("validUUID = %q", got)
	}
	for _, bad := range []string{"", "4c4c4544004235108051b4c04f4d4e32", "4c4c4544-0042-3510-8051-b4c04f4d4eZZ", "'; DROP TABLE"} {
		if validUUID(bad) != "" {
			t.Errorf("validUUID(%q) bo'sh bo'lishi kerak", bad)
		}
	}
	if validIP("192.168.1.23") != "192.168.1.23" || validIP("::ffff:10.0.0.5") != "10.0.0.5" || validIP("fe80::1%eth0") != "" || validIP("abc") != "" {
		t.Error("validIP")
	}
	if validMAC("e8-9c-25-78-6e-5e") != "E8:9C:25:78:6E:5E" || validMAC("zz") != "" {
		t.Error("validMAC")
	}
}
