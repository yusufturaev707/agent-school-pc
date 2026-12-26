package inventory

import (
	"context"
	"os"
	"testing"
)

// Jonli sinov: shu kompyuterdagi haqiqiy qurilmalar (LIVE=1 bo'lsa).
func TestLivePeripherals(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE=1 bilan ishga tushiring")
	}
	list, err := CollectPeripherals(context.Background())
	if err != nil {
		t.Logf("ogohlantirish: %v", err)
	}
	for _, p := range list {
		t.Logf("%-9s %-9s %-28q vendor=%-14q usb=%s cap=%d detail=%q serial=%q id=%s", p.Kind, p.Bus, p.Name, p.Vendor, p.USBID, p.CapacityBytes, p.Detail, p.Serial, p.ID)
	}
	if len(list) == 0 {
		t.Error("hech qanday qurilma topilmadi")
	}
}
