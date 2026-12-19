package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yusufpapurcu/wmi"
)

// WMI klasslari — faqat kerakli maydonlar (wmi kutubxonasi SELECT'ni shulardan quradi).
type win32Processor struct {
	Name         string
	Manufacturer string
	ProcessorId  string
	DeviceID     string
}

type win32BaseBoard struct {
	Manufacturer string
	Product      string
	SerialNumber string
}

type win32PhysicalMemory struct {
	Manufacturer  string
	PartNumber    string
	SerialNumber  string
	DeviceLocator string
	Capacity      uint64
}

type win32DiskDrive struct {
	Model         string
	SerialNumber  string
	InterfaceType string
	Size          uint64
}

type win32VideoController struct {
	Name                 string
	AdapterCompatibility string
	PNPDeviceID          string
}

type win32NetworkAdapter struct {
	Name         string
	Manufacturer string
	MACAddress   string
	PNPDeviceID  string
}

func collectHardware(_ context.Context) ([]Component, error) {
	var comps []Component
	var errs []error
	// Struct nomi Go uslubida (win32Processor), WMI klass nomi esa aniq beriladi.
	query := func(dst any, class, where string) bool {
		if err := wmi.Query(wmi.CreateQuery(dst, where, class), dst); err != nil {
			errs = append(errs, fmt.Errorf("WMI %T: %w", dst, err))
			return false
		}
		return true
	}

	var cpus []win32Processor
	if query(&cpus, "Win32_Processor", "") {
		for _, c := range cpus {
			// CPU'da haqiqiy serial yo'q; ProcessorId — model identifikatori (bir xil CPU'larda bir xil)
			comps = append(comps, Component{Kind: KindCPU, Model: c.Name, Vendor: c.Manufacturer, Slot: c.DeviceID})
		}
	}

	var boards []win32BaseBoard
	if query(&boards, "Win32_BaseBoard", "") {
		for _, b := range boards {
			comps = append(comps, Component{Kind: KindMotherboard, Serial: b.SerialNumber, Model: b.Product, Vendor: b.Manufacturer})
		}
	}

	var rams []win32PhysicalMemory
	if query(&rams, "Win32_PhysicalMemory", "") {
		for _, m := range rams {
			comps = append(comps, Component{
				Kind: KindRAM, Serial: m.SerialNumber, Model: strings.TrimSpace(m.PartNumber),
				Vendor: m.Manufacturer, Slot: m.DeviceLocator, CapacityBytes: m.Capacity,
			})
		}
	}

	var disks []win32DiskDrive
	if query(&disks, "Win32_DiskDrive", "") {
		for _, d := range disks {
			if strings.EqualFold(d.InterfaceType, "USB") {
				continue // fleshkalar — har safar "yangi disk" ogohlantirishi bermasin
			}
			comps = append(comps, Component{Kind: KindDisk, Serial: d.SerialNumber, Model: d.Model, CapacityBytes: d.Size})
		}
	}

	var gpus []win32VideoController
	if query(&gpus, "Win32_VideoController", "") {
		for _, g := range gpus {
			// GPU'da serial yo'q; PNPDeviceID qurilma va slotni aniq ko'rsatadi
			comps = append(comps, Component{Kind: KindGPU, Model: g.Name, Vendor: g.AdapterCompatibility, Slot: g.PNPDeviceID})
		}
	}

	var nics []win32NetworkAdapter
	if query(&nics, "Win32_NetworkAdapter", "WHERE PhysicalAdapter = TRUE AND MACAddress IS NOT NULL") {
		for _, n := range nics {
			id := strings.ToUpper(n.PNPDeviceID)
			if strings.HasPrefix(id, "ROOT\\") || strings.HasPrefix(id, "SWD\\") || strings.HasPrefix(id, "USB\\") {
				continue // virtual va USB adapterlar
			}
			comps = append(comps, Component{Kind: KindNIC, Serial: n.MACAddress, Model: n.Name, Vendor: n.Manufacturer})
		}
	}

	return comps, errors.Join(errs...)
}
