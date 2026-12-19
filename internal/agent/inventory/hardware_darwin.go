package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// collectHardware — `system_profiler -json` asosida.
// Apple Silicon'da RAM va disk SoC ichida — alohida serial yo'q, model+slot bo'yicha kuzatiladi.
func collectHardware(ctx context.Context) ([]Component, error) {
	out, err := exec.CommandContext(ctx, "system_profiler", "-json",
		"SPHardwareDataType", "SPMemoryDataType", "SPNVMeDataType", "SPSerialATADataType", "SPDisplaysDataType", "SPCameraDataType").Output()
	if err != nil {
		return nil, fmt.Errorf("system_profiler: %w", err)
	}
	var data map[string][]map[string]any
	if err := json.Unmarshal(out, &data); err != nil {
		return nil, err
	}
	s := func(m map[string]any, key string) string {
		v, _ := m[key].(string)
		return v
	}

	var comps []Component
	for _, hw := range data["SPHardwareDataType"] {
		comps = append(comps,
			Component{Kind: KindMotherboard, Serial: s(hw, "serial_number"), Model: s(hw, "machine_model"), Vendor: "Apple"},
			Component{Kind: KindCPU, Model: firstNonEmpty(s(hw, "chip_type"), s(hw, "cpu_type")), Slot: "CPU0"},
		)
	}
	for _, mem := range data["SPMemoryDataType"] {
		items, _ := mem["_items"].([]any)
		if len(items) == 0 { // Apple Silicon: bitta yozuv
			comps = append(comps, Component{Kind: KindRAM, Model: s(mem, "dimm_type"), Vendor: s(mem, "dimm_manufacturer"), Slot: "SoC",
				Type: NormalizeMemoryType(s(mem, "dimm_type"))})
		}
		for _, it := range items {
			m, _ := it.(map[string]any)
			if strings.EqualFold(s(m, "dimm_status"), "empty") {
				continue
			}
			comps = append(comps, Component{Kind: KindRAM, Serial: s(m, "dimm_serial_number"), Model: s(m, "dimm_part_number"),
				Vendor: s(m, "dimm_manufacturer"), Slot: s(m, "_name"), Type: NormalizeMemoryType(s(m, "dimm_type"))})
		}
	}
	for _, key := range []string{"SPNVMeDataType", "SPSerialATADataType"} {
		for _, ctrl := range data[key] {
			items, _ := ctrl["_items"].([]any)
			for _, it := range items {
				m, _ := it.(map[string]any)
				t := protocol.DiskNVMe
				if key == "SPSerialATADataType" {
					t = map[string]string{"Solid State": protocol.DiskSSD, "Rotational": protocol.DiskHDD}[s(m, "spsata_medium_type")]
				}
				comps = append(comps, Component{Kind: KindDisk, Serial: s(m, "device_serial"), Model: s(m, "device_model"), Slot: s(m, "bsd_name"), Type: t})
			}
		}
	}
	for _, g := range data["SPDisplaysDataType"] {
		comps = append(comps, Component{Kind: KindGPU, Model: s(g, "sppci_model"), Vendor: s(g, "spdisplays_vendor"), Slot: s(g, "sppci_bus")})
	}

	for _, c := range data["SPCameraDataType"] {
		comps = append(comps, Component{Kind: KindCamera, Model: s(c, "_name"), Slot: firstNonEmpty(s(c, "spcamera_unique-id"), s(c, "_name"))})
	}

	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if strings.HasPrefix(ifc.Name, "en") && len(ifc.HardwareAddr) > 0 {
			comps = append(comps, Component{Kind: KindNIC, Serial: ifc.HardwareAddr.String(), Model: ifc.Name})
		}
	}
	return comps, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
