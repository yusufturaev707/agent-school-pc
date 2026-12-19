package inventory

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// collectHardware — root huquqi kerak (dmidecode, /sys/class/dmi/id/board_serial).
func collectHardware(ctx context.Context) ([]Component, error) {
	var comps []Component
	var errs []error

	comps = append(comps, Component{
		Kind:   KindMotherboard,
		Serial: readSys("/sys/class/dmi/id/board_serial"),
		Model:  readSys("/sys/class/dmi/id/board_name"),
		Vendor: readSys("/sys/class/dmi/id/board_vendor"),
	})

	cpus, err := linuxCPUs()
	errs = append(errs, err)
	comps = append(comps, cpus...)

	rams, err := linuxRAM(ctx)
	errs = append(errs, err)
	comps = append(comps, rams...)

	disks, err := linuxDisks(ctx)
	errs = append(errs, err)
	comps = append(comps, disks...)

	gpus, err := linuxGPUs(ctx)
	errs = append(errs, err)
	comps = append(comps, gpus...)

	comps = append(comps, linuxNICs()...)
	comps = append(comps, linuxCameras()...)
	return comps, errors.Join(errs...)
}

func readSys(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// linuxCPUs — har bir jismoniy protsessor (physical id) bitta komponent.
func linuxCPUs() ([]Component, error) {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	seen := map[string]Component{}
	var model, vendor, physID string
	flush := func() {
		if model != "" {
			if physID == "" {
				physID = "0"
			}
			seen[physID] = Component{Kind: KindCPU, Model: model, Vendor: vendor, Slot: "CPU" + physID}
		}
		model, vendor, physID = "", "", ""
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		key, val, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(key) {
		case "model name":
			model = strings.TrimSpace(val)
		case "vendor_id":
			vendor = strings.TrimSpace(val)
		case "physical id":
			physID = strings.TrimSpace(val)
		}
	}
	flush()
	out := make([]Component, 0, len(seen))
	for _, c := range seen {
		out = append(out, c)
	}
	return out, nil
}

// linuxRAM — `dmidecode -t 17` (Memory Device) chiqishini o'qiydi.
func linuxRAM(ctx context.Context) ([]Component, error) {
	out, err := exec.CommandContext(ctx, "dmidecode", "-t", "17").Output()
	if err != nil {
		return nil, fmt.Errorf("dmidecode: %w", err)
	}
	var comps []Component
	for _, block := range strings.Split(string(out), "\n\n") {
		if !strings.Contains(block, "Memory Device") {
			continue
		}
		fields := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), ":"); ok {
				fields[k] = strings.TrimSpace(v)
			}
		}
		size := fields["Size"]
		if size == "" || strings.HasPrefix(size, "No Module") {
			continue // bo'sh slot
		}
		comps = append(comps, Component{
			Kind: KindRAM, Serial: fields["Serial Number"], Model: fields["Part Number"],
			Vendor: fields["Manufacturer"], Slot: fields["Locator"], CapacityBytes: parseSize(size),
			Type: NormalizeMemoryType(fields["Type"]),
		})
	}
	return comps, nil
}

// parseSize "8 GB" / "8192 MB" -> bayt
func parseSize(s string) uint64 {
	num, unit, _ := strings.Cut(s, " ")
	n, err := strconv.ParseUint(num, 10, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(unit) {
	case "KB":
		return n << 10
	case "MB":
		return n << 20
	case "GB":
		return n << 30
	case "TB":
		return n << 40
	}
	return n
}

func linuxDisks(ctx context.Context) ([]Component, error) {
	out, err := exec.CommandContext(ctx, "lsblk", "-J", "-d", "-b", "-o", "NAME,SERIAL,MODEL,SIZE,TYPE,TRAN,ROTA").Output()
	if err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	var parsed struct {
		Blockdevices []struct {
			Name, Serial, Model, Type, Tran *string
			Size                            json.Number
			Rota                            json.RawMessage // yangi lsblk: true/false, eskisi: "1"/"0"
		} `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	var comps []Component
	for _, d := range parsed.Blockdevices {
		if str(d.Type) != "disk" || str(d.Tran) == "usb" {
			continue
		}
		size, _ := strconv.ParseUint(d.Size.String(), 10, 64)
		comps = append(comps, Component{Kind: KindDisk, Serial: str(d.Serial), Model: str(d.Model), Slot: str(d.Name),
			CapacityBytes: size, Type: linuxDiskType(str(d.Name), str(d.Tran), d.Rota)})
	}
	return comps, nil
}

// linuxGPUs — `lspci -mm`: 00:02.0 "VGA compatible controller" "Intel Corporation" "UHD Graphics 620" ...
func linuxGPUs(ctx context.Context) ([]Component, error) {
	out, err := exec.CommandContext(ctx, "lspci", "-mm").Output()
	if err != nil {
		return nil, fmt.Errorf("lspci: %w", err)
	}
	var comps []Component
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Split(line, `"`)
		if len(parts) < 7 {
			continue
		}
		class := parts[1]
		if !strings.Contains(class, "VGA") && !strings.Contains(class, "3D") && !strings.Contains(class, "Display") {
			continue
		}
		comps = append(comps, Component{Kind: KindGPU, Slot: strings.TrimSpace(parts[0]), Vendor: parts[3], Model: parts[5]})
	}
	return comps, nil
}

// linuxNICs — faqat jismoniy (PCI) adapterlar: /sys/class/net/X/device mavjud va USB emas.
func linuxNICs() []Component {
	entries, _ := os.ReadDir("/sys/class/net")
	var comps []Component
	for _, e := range entries {
		base := filepath.Join("/sys/class/net", e.Name())
		dev, err := filepath.EvalSymlinks(filepath.Join(base, "device"))
		if err != nil || strings.Contains(dev, "/usb") {
			continue
		}
		comps = append(comps, Component{Kind: KindNIC, Serial: readSys(filepath.Join(base, "address")), Model: e.Name()})
	}
	return comps
}

// linuxDiskType — NVMe (nvme0n1 yoki TRAN=nvme), aylanmaydigan disk — SSD, aylanadigan — HDD.
func linuxDiskType(name, tran string, rota json.RawMessage) string {
	if strings.HasPrefix(name, "nvme") || tran == "nvme" {
		return protocol.DiskNVMe
	}
	switch strings.Trim(string(rota), `"`) {
	case "false", "0":
		return protocol.DiskSSD
	case "true", "1":
		return protocol.DiskHDD
	}
	return ""
}

// linuxCameras — V4L2 qurilmalari: bitta kamera bir nechta /dev/videoN yaratadi, asosiysi index=0.
func linuxCameras() []Component {
	entries, _ := os.ReadDir("/sys/class/video4linux")
	var comps []Component
	for _, e := range entries {
		base := filepath.Join("/sys/class/video4linux", e.Name())
		if idx := readSys(filepath.Join(base, "index")); idx != "" && idx != "0" {
			continue
		}
		comps = append(comps, Component{Kind: KindCamera, Model: readSys(filepath.Join(base, "name")), Slot: e.Name()})
	}
	return comps
}
