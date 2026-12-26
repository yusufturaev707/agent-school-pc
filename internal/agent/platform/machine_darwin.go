package platform

import (
	"os/exec"
	"regexp"
)

var ioPlatformUUID = regexp.MustCompile(`"IOPlatformUUID"\s*=\s*"([0-9A-Fa-f-]{36})"`)

// MachineUUID — IOPlatformUUID (SMBIOS tizim UUID'i).
func MachineUUID() string {
	out, err := exec.Command("ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
	if err != nil {
		return ""
	}
	if m := ioPlatformUUID.FindSubmatch(out); m != nil {
		return normalizeUUID(string(m[1]))
	}
	return ""
}
