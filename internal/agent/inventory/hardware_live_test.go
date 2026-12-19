package inventory

import (
	"context"
	"os"
	"testing"
)

// TestLiveHardware — shu kompyuterning haqiqiy inventari (qo'lda tekshirish uchun):
//
//	SCHOOL_LIVE_HW=1 go test -run TestLiveHardware -v ./internal/agent/inventory/
func TestLiveHardware(t *testing.T) {
	if os.Getenv("SCHOOL_LIVE_HW") == "" {
		t.Skip("SCHOOL_LIVE_HW berilmagan")
	}
	comps, err := CollectHardware(context.Background())
	if err != nil {
		t.Log("xato (qisman):", err)
	}
	for _, c := range comps {
		t.Logf("%-11s type=%-6q cap=%-14d model=%q vendor=%q", c.Kind, c.Type, c.CapacityBytes, c.Model, c.Vendor)
	}
	if len(comps) == 0 {
		t.Fatal("komponent topilmadi")
	}
}
