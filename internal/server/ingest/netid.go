package ingest

import (
	"net"
	"net/netip"
	"strings"
)

// Agentdan kelgan identifikatorlar DB'ga faqat to'g'ri formatda yoziladi: noto'g'ri qiymat
// bo'sh qatorga aylanadi va so'rov avvalgi qiymatni saqlab qoladi (coalesce(nullif(...))).

// validUUID — "4C4C4544-0042-3510-8051-B4C04F4D4E32" (36 belgi, hex va chiziqcha).
func validUUID(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 36 {
		return ""
	}
	for i, r := range s {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (r == '-') || (!dash && !strings.ContainsRune("0123456789ABCDEF", r)) {
			return ""
		}
	}
	return s
}

// validIP — IPv4 yoki IPv6 (zona indeksisiz), kanonik ko'rinishda.
func validIP(s string) string {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || a.Zone() != "" {
		return ""
	}
	return a.Unmap().String()
}

// validMAC — "AA:BB:CC:DD:EE:FF".
func validMAC(s string) string {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(hw) != 6 {
		return ""
	}
	return strings.ToUpper(hw.String())
}
