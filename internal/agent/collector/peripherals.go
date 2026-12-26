package collector

import (
	"context"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	// Fleshka bir necha daqiqaga ulanib uzilishi mumkin — tez-tez tekshiramiz (bitta so'rov ~0.5 s).
	peripheralsInterval = time.Minute
	firstPeripherals    = 45 * time.Second
	maxPeripherals      = 200
)

// peripheralsLoop — ulangan tashqi qurilmalar o'zgarsa (yoki server so'rasa) serverga surat yuboradi.
// Ulash/uzish tarixini server suratlarni solishtirib o'zi yozadi.
func (c *Collector) peripheralsLoop(ctx context.Context) {
	timer := time.NewTimer(firstPeripherals)
	defer timer.Stop()
	lastHash := ""
	for {
		force := false
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.peripheralsNow:
			force = true
		}
		list, err := inventory.CollectPeripherals(ctx)
		if err != nil {
			c.Log.Debug("tashqi qurilmalar to'liq o'qilmadi", "err", err)
		}
		if len(list) > maxPeripherals {
			list = list[:maxPeripherals]
		}
		// Xato bo'lsa va hech narsa topilmasa — bo'sh ro'yxat yubormaymiz (aks holda server "hammasi uzildi" deb yozadi)
		if err == nil || len(list) > 0 {
			hash := inventory.PeripheralsHash(list)
			if hash != lastHash || force {
				if list == nil {
					list = []inventory.Peripheral{}
				}
				c.emit.Peripherals(&protocol.PeripheralList{Hash: hash, Items: list})
				lastHash = hash
			}
		}
		timer.Reset(peripheralsInterval)
	}
}
