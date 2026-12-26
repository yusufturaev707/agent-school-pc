package collector

import (
	"testing"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestUserSoftwareDefaults(t *testing.T) {
	got := userSoftwareDefaults([]inventory.Software{
		// Eski Guardian: faqat nom va versiya
		{Name: "Zoom Workplace", Version: "7.2.5"},
		// Yangi Guardian: maydonlar to'liq — o'zgartirilmaydi
		{Name: "Telegram Desktop", Scope: protocol.SoftwareUser, IconKey: "exe:telegram.exe"},
	})
	if got[0].Scope != protocol.SoftwareUser || got[0].IconKey != "sw:zoom workplace" {
		t.Errorf("eski Guardian yozuvi: %+v", got[0])
	}
	if got[1].IconKey != "exe:telegram.exe" {
		t.Errorf("yangi Guardian yozuvi o'zgardi: %+v", got[1])
	}
}
