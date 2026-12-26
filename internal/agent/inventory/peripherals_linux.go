package inventory

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Linux: /sys/bus/usb/devices (USB qurilma va uning interfeys sinflari) va /sys/class/drm (monitor EDID).
// Oddiy foydalanuvchi huquqi yetarli.

const sysUSB = "/sys/bus/usb/devices"

func sysAttr(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func collectPeripherals(_ context.Context) ([]Peripheral, error) {
	out := usbPeripherals()
	out = append(out, drmMonitors()...)
	return out, nil
}

func usbPeripherals() []Peripheral {
	entries, err := os.ReadDir(sysUSB)
	if err != nil {
		return nil
	}
	var out []Peripheral
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(name, ":") || strings.HasPrefix(name, "usb") { // interfeyslar va root hub'lar
			continue
		}
		dir := filepath.Join(sysUSB, name)
		vid, pid := strings.ToUpper(sysAttr(dir, "idVendor")), strings.ToUpper(sysAttr(dir, "idProduct"))
		if vid == "" || vid == "1D6B" || sysAttr(dir, "bDeviceClass") == "09" { // hub
			continue
		}
		kinds := usbInterfaceKinds(dir, name)
		if len(kinds) == 0 {
			continue
		}
		product := cleanDeviceName(sysAttr(dir, "product"))
		vendor := usbVendorName(vid)
		if vendor == "" {
			vendor = strings.TrimSpace(sysAttr(dir, "manufacturer"))
		}
		serial := sysAttr(dir, "serial")
		for _, k := range kinds {
			p := Peripheral{
				ID: name + "/" + vid + ":" + pid, Kind: k, Name: product, Vendor: vendor, Serial: serial,
				Bus: protocol.BusUSB, USBID: vid + ":" + pid,
			}
			if p.Name == "" || isGenericName(p.Name) {
				p.Name = genericName(k)
			}
			if k == protocol.PeriphStorage {
				p.CapacityBytes = blockSize(dir)
				if p.CapacityBytes == 0 {
					continue // bo'sh karta o'quvchi
				}
			}
			out = append(out, p)
		}
	}
	return out
}

// usbInterfaceKinds — interfeys sinflari bo'yicha turlar (bitta qurilmada bir nechta bo'lishi mumkin).
func usbInterfaceKinds(dir, name string) []string {
	ifaces, _ := filepath.Glob(filepath.Join(dir, name+":*"))
	seen := map[string]bool{}
	var kinds []string
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	for _, i := range ifaces {
		class, proto := sysAttr(i, "bInterfaceClass"), sysAttr(i, "bInterfaceProtocol")
		switch class {
		case "03": // HID
			switch proto {
			case "01":
				add(protocol.PeriphKeyboard)
			case "02":
				add(protocol.PeriphMouse)
			}
		case "08":
			add(protocol.PeriphStorage)
		case "0e":
			add(protocol.PeriphCamera)
		case "01":
			add(protocol.PeriphAudio)
		case "07":
			add(protocol.PeriphPrinter)
		case "0b":
			add(protocol.PeriphReader)
		case "06":
			add(protocol.PeriphPhone) // PTP/MTP
		case "02", "0a":
			add(protocol.PeriphNetwork)
		}
	}
	// Ovoz + kamera birga bo'lsa (veb-kamera mikrofoni) — faqat kamera
	if seen[protocol.PeriphCamera] && seen[protocol.PeriphAudio] {
		k := kinds[:0]
		for _, x := range kinds {
			if x != protocol.PeriphAudio {
				k = append(k, x)
			}
		}
		kinds = k
	}
	return kinds
}

// blockSize — USB disk hajmi (/sys/block/sdX/size * 512).
func blockSize(dir string) uint64 {
	matches, _ := filepath.Glob(filepath.Join(dir, "*", "host*", "target*", "*", "block", "*", "size"))
	for _, m := range matches {
		if n, err := strconv.ParseUint(strings.TrimSpace(sysAttr(filepath.Dir(m), "size")), 10, 64); err == nil && n > 0 {
			return n * 512
		}
	}
	return 0
}

// drmMonitors — ulangan monitorlar (EDID'dan nom, ishlab chiqaruvchi, o'lcham).
func drmMonitors() []Peripheral {
	conns, _ := filepath.Glob("/sys/class/drm/card*-*")
	var out []Peripheral
	for _, c := range conns {
		if sysAttr(c, "status") != "connected" {
			continue
		}
		edid, err := os.ReadFile(filepath.Join(c, "edid"))
		if err != nil || len(edid) < 128 {
			continue
		}
		e := parseEDID(edid)
		conn := strings.SplitN(filepath.Base(c), "-", 2)
		cname := ""
		if len(conn) == 2 {
			cname = strings.TrimRight(conn[1], "-0123456789")
		}
		p := Peripheral{
			Kind: protocol.PeriphMonitor, Name: e.name, Vendor: monitorVendorName(e.mfg), Serial: e.serial,
			Bus: protocol.BusDisplay, ID: "DISPLAY\\" + e.mfg + e.product + "\\" + e.serial,
		}
		switch cname {
		case "eDP", "LVDS", "DSI":
			p.Bus = protocol.BusInternal
			cname = ""
			if p.Name == "" {
				p.Name = "Ichki ekran"
			}
		case "HDMI-A", "HDMI":
			cname = "HDMI"
		case "DP":
			cname = "DisplayPort"
		}
		p.Detail = monitorDetail(diagonalInches(e.wCM, e.hCM), cname, e.year)
		out = append(out, p)
	}
	return out
}
