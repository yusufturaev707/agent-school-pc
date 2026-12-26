package inventory

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// macOS: system_profiler (USB va monitorlar). Oddiy foydalanuvchi huquqi yetarli.

type spItem struct {
	Name         string   `json:"_name"`
	Manufacturer string   `json:"manufacturer"`
	VendorID     string   `json:"vendor_id"`  // "0x046d  (Logitech Inc.)"
	ProductID    string   `json:"product_id"` // "0xc52b"
	Serial       string   `json:"serial_num"`
	Items        []spItem `json:"_items"`
	// Monitorlar (SPDisplaysDataType -> ndrvs)
	Displays  []spDisplay `json:"spdisplays_ndrvs"`
	Removable string      `json:"Removable Media"`
	Size      uint64      `json:"size_in_bytes"`
}

type spDisplay struct {
	Name     string `json:"_name"`
	Internal string `json:"spdisplays_connection_type"` // "spdisplays_internal"
	Vendor   string `json:"_spdisplays_display-vendor-id"`
	Serial   string `json:"_spdisplays_display-serial-number"`
	Year     string `json:"_spdisplays_display-year"`
}

func collectPeripherals(ctx context.Context) ([]Peripheral, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "system_profiler", "-json", "SPUSBDataType", "SPDisplaysDataType").Output()
	if err != nil {
		return nil, err
	}
	var data map[string][]spItem
	if err := json.Unmarshal(out, &data); err != nil {
		return nil, err
	}
	var list []Peripheral
	var walk func(items []spItem)
	walk = func(items []spItem) {
		for _, it := range items {
			if p, ok := macUSB(it); ok {
				list = append(list, p)
			}
			walk(it.Items)
		}
	}
	walk(data["SPUSBDataType"])
	for _, gpu := range data["SPDisplaysDataType"] {
		for _, d := range gpu.Displays {
			p := Peripheral{Kind: protocol.PeriphMonitor, Name: d.Name, Bus: protocol.BusDisplay, Serial: d.Serial,
				ID: "display:" + d.Name + ":" + d.Serial, Detail: d.Year}
			if strings.Contains(d.Internal, "internal") {
				p.Bus = protocol.BusInternal
			}
			list = append(list, p)
		}
	}
	return list, nil
}

func macUSB(it spItem) (Peripheral, bool) {
	if it.VendorID == "" || strings.Contains(strings.ToLower(it.Name), "hub") {
		return Peripheral{}, false
	}
	vid := strings.ToUpper(strings.TrimPrefix(strings.Fields(it.VendorID)[0], "0x"))
	pid := ""
	if f := strings.Fields(it.ProductID); len(f) > 0 {
		pid = strings.ToUpper(strings.TrimPrefix(f[0], "0x"))
	}
	n := strings.ToLower(it.Name)
	kind := protocol.PeriphOther
	switch {
	case strings.Contains(n, "keyboard"):
		kind = protocol.PeriphKeyboard
	case strings.Contains(n, "mouse") || strings.Contains(n, "trackpad"):
		kind = protocol.PeriphMouse
	case strings.Contains(n, "camera") || strings.Contains(n, "webcam"):
		kind = protocol.PeriphCamera
	case strings.Contains(n, "headset") || strings.Contains(n, "audio") || strings.Contains(n, "speaker"):
		kind = protocol.PeriphAudio
	case it.Removable != "" || it.Size > 0 || strings.Contains(n, "flash") || strings.Contains(n, "disk"):
		kind = protocol.PeriphStorage
	case strings.Contains(n, "iphone") || strings.Contains(n, "ipad") || strings.Contains(n, "android"):
		kind = protocol.PeriphPhone
	}
	vendor := usbVendorName(vid)
	if vendor == "" {
		vendor = it.Manufacturer
	}
	return Peripheral{
		ID: "usb:" + vid + ":" + pid + ":" + it.Serial, Kind: kind, Name: cleanDeviceName(it.Name), Vendor: vendor,
		Serial: it.Serial, Bus: protocol.BusUSB, USBID: vid + ":" + pid, CapacityBytes: it.Size,
	}, true
}
