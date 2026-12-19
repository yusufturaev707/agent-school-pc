package platform

import (
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procGetTickCount64 = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount64")

// BootTime — kompyuter oxirgi marta yoqilgan vaqt.
func BootTime() (time.Time, error) {
	ms, _, _ := procGetTickCount64.Call()
	return time.Now().Add(-time.Duration(ms) * time.Millisecond).Truncate(time.Second), nil
}

// IsAdmin — jarayon administrator (UAC elevated) huquqi bilan ishlayaptimi.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// OSVersion — masalan "Windows 10 Pro 22H2 (build 19045)".
func OSVersion() string {
	v := windows.RtlGetVersion()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("ProductName")
	display, _, _ := k.GetStringValue("DisplayVersion")
	// Windows 11 registrda hanuz "Windows 10" deb yozilgan — build raqami bo'yicha tuzatamiz
	if v.BuildNumber >= 22000 && len(name) > 10 && name[:10] == "Windows 10" {
		name = "Windows 11" + name[10:]
	}
	return fmt.Sprintf("%s %s (build %d)", name, display, v.BuildNumber)
}
