package inventory

import (
	"fmt"
	"strings"
)

type edidInfo struct {
	mfg, product, name, serial string
	wCM, hCM, year             int
}

// parseEDID — EDID 1.x asosiy bloki (128 bayt): ishlab chiqaruvchi kodi, mahsulot kodi, o'lcham,
// yil va matnli deskriptorlar (0xFC — nom, 0xFF — seriya raqami).
func parseEDID(b []byte) edidInfo {
	var e edidInfo
	if len(b) < 128 || b[0] != 0x00 || b[1] != 0xFF || b[7] != 0x00 {
		return e
	}
	id := uint16(b[8])<<8 | uint16(b[9])
	e.mfg = string([]byte{byte('A' - 1 + (id>>10)&0x1F), byte('A' - 1 + (id>>5)&0x1F), byte('A' - 1 + id&0x1F)})
	e.product = fmt.Sprintf("%04X", uint16(b[11])<<8|uint16(b[10]))
	e.wCM, e.hCM = int(b[21]), int(b[22])
	if b[17] > 0 {
		e.year = 1990 + int(b[17])
	}
	for off := 54; off+18 <= 126; off += 18 {
		d := b[off : off+18]
		if d[0] != 0 || d[1] != 0 {
			continue // vaqt deskriptori
		}
		text := strings.TrimSpace(strings.SplitN(string(d[5:18]), "\n", 2)[0])
		switch d[3] {
		case 0xFC:
			e.name = text
		case 0xFF:
			e.serial = text
		}
	}
	return e
}
