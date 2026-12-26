package platform

import "github.com/yusufpapurcu/wmi"

type win32ComputerSystemProduct struct {
	UUID string
}

// MachineUUID — SMBIOS tizim UUID'i (BIOS'da yozilgan, OS qayta o'rnatilsa ham o'zgarmaydi).
func MachineUUID() string {
	var list []win32ComputerSystemProduct
	if err := wmi.Query(wmi.CreateQuery(&list, "", "Win32_ComputerSystemProduct"), &list); err != nil {
		return ""
	}
	for _, p := range list {
		if u := normalizeUUID(p.UUID); u != "" {
			return u
		}
	}
	return ""
}
