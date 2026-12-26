package platform

import "os"

// MachineUUID — SMBIOS tizim UUID'i. /sys/class/dmi/id/product_uuid faqat root'ga ochiq:
// agent oddiy foydalanuvchi bilan ishlasa — /etc/machine-id (OS o'rnatilganda yaratiladi).
func MachineUUID() string {
	if b, err := os.ReadFile("/sys/class/dmi/id/product_uuid"); err == nil {
		if u := normalizeUUID(string(b)); u != "" {
			return u
		}
	}
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if b, err := os.ReadFile(p); err == nil {
			if u := uuidFromHex(string(b)); u != "" {
				return u
			}
		}
	}
	return ""
}
