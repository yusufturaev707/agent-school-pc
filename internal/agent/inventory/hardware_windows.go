package inventory

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/yusufpapurcu/wmi"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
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
	Index         uint32
	Model         string
	SerialNumber  string
	InterfaceType string
	Size          uint64
}

// RAM turi alohida so'raladi: SMBIOSMemoryType faqat Windows 10+ da bor — eski Windows'da
// asosiy so'rov buzilmasin.
type win32MemoryTypeNew struct {
	DeviceLocator    string
	SMBIOSMemoryType uint32
	MemoryType       uint16
}

type win32MemoryTypeOld struct {
	DeviceLocator string
	MemoryType    uint16
}

// msftPhysicalDisk — Storage API (Windows 8+): disk turi (SSD/HDD) va shinasi (NVMe).
type msftPhysicalDisk struct {
	DeviceId  string
	MediaType uint16 // 3 HDD, 4 SSD, 5 SCM, 0 noma'lum
	BusType   uint16 // 17 NVMe, 11 SATA, 7 USB ...
}

type win32PnPEntity struct {
	Name        string
	PNPDeviceID string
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
		types := memoryTypes()
		for _, m := range rams {
			comps = append(comps, Component{
				Kind: KindRAM, Serial: m.SerialNumber, Model: strings.TrimSpace(m.PartNumber),
				Vendor: m.Manufacturer, Slot: m.DeviceLocator, CapacityBytes: m.Capacity, Type: types[m.DeviceLocator],
			})
		}
	}

	var disks []win32DiskDrive
	if query(&disks, "Win32_DiskDrive", "") {
		types := diskTypes()
		for _, d := range disks {
			if strings.EqualFold(d.InterfaceType, "USB") {
				continue // fleshkalar — har safar "yangi disk" ogohlantirishi bermasin
			}
			t := types[strconv.FormatUint(uint64(d.Index), 10)]
			if t == "" {
				t = diskTypeFromModel(d.Model)
			}
			comps = append(comps, Component{Kind: KindDisk, Serial: d.SerialNumber, Model: d.Model, CapacityBytes: d.Size, Type: t})
		}
	}

	comps = append(comps, cameras()...)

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

// Qo'shimcha so'rovlar ixtiyoriy: eski Windows'da klass yoki maydon bo'lmasa — xato emas,
// faqat tur noma'lum bo'lib qoladi (asosiy inventar baribir yuboriladi).

// memoryTypes — slot (DeviceLocator) → "DDR4".
func memoryTypes() map[string]string {
	out := map[string]string{}
	var mods []win32MemoryTypeNew
	if err := wmi.Query(wmi.CreateQuery(&mods, "", "Win32_PhysicalMemory"), &mods); err == nil {
		for _, m := range mods {
			t := MemoryTypeFromSMBIOS(m.SMBIOSMemoryType)
			if t == "" {
				t = MemoryTypeFromSMBIOS(uint32(m.MemoryType))
			}
			out[m.DeviceLocator] = t
		}
		return out
	}
	var old []win32MemoryTypeOld // Windows 7/8: faqat MemoryType (DDR4 va undan yangilarini bilmaydi)
	if err := wmi.Query(wmi.CreateQuery(&old, "", "Win32_PhysicalMemory"), &old); err == nil {
		for _, m := range old {
			out[m.DeviceLocator] = MemoryTypeFromSMBIOS(uint32(m.MemoryType))
		}
	}
	return out
}

// diskTypes — Win32_DiskDrive.Index → "NVMe" | "SSD" | "HDD".
func diskTypes() map[string]string {
	out := map[string]string{}
	var disks []msftPhysicalDisk
	q := wmi.CreateQuery(&disks, "", "MSFT_PhysicalDisk")
	if err := wmi.QueryNamespace(q, &disks, `root\Microsoft\Windows\Storage`); err != nil {
		return out
	}
	for _, d := range disks {
		switch {
		case d.BusType == 17:
			out[d.DeviceId] = protocol.DiskNVMe
		case d.MediaType == 4 || d.MediaType == 5:
			out[d.DeviceId] = protocol.DiskSSD
		case d.MediaType == 3:
			out[d.DeviceId] = protocol.DiskHDD
		}
	}
	return out
}

// cameras — veb-kameralar: Windows 10+ "Camera" klassi yoki UVC drayveri (usbvideo — Windows 7 ham).
func cameras() []Component {
	var list []win32PnPEntity
	q := wmi.CreateQuery(&list, "WHERE PNPClass = 'Camera' OR Service = 'usbvideo'", "Win32_PnPEntity")
	if err := wmi.Query(q, &list); err != nil {
		list = nil
		q = wmi.CreateQuery(&list, "WHERE Service = 'usbvideo'", "Win32_PnPEntity")
		if err := wmi.Query(q, &list); err != nil {
			return nil
		}
	}
	comps := make([]Component, 0, len(list))
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.PNPDeviceID] {
			continue
		}
		seen[c.PNPDeviceID] = true
		comps = append(comps, Component{Kind: KindCamera, Model: c.Name, Slot: c.PNPDeviceID})
	}
	return comps
}
