package usage

import (
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetLastInputInfo = user32.NewProc("GetLastInputInfo")
	procGetTickCount     = kernel32.NewProc("GetTickCount")
)

// Foreground — hozir aktiv bo'lgan oynaning dasturi (exe nomi va to'liq yo'li).
func Foreground() (app, path string, ok bool) {
	hwnd := windows.GetForegroundWindow()
	if hwnd == 0 {
		return "", "", false // masalan, ekran qulflangan
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		return "", "", false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", "", false
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", "", false
	}
	path = windows.UTF16ToString(buf[:size])
	return filepath.Base(path), path, true
}

// IdleTime — oxirgi klaviatura/sichqoncha harakatidan beri o'tgan vaqt.
func IdleTime() time.Duration {
	info := struct {
		cbSize uint32
		dwTime uint32
	}{cbSize: 8}
	if r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0
	}
	tick, _, _ := procGetTickCount.Call()
	// uint32 ayirish — 49.7 kunlik tick to'lib qaytishida ham to'g'ri ishlaydi
	return time.Duration(uint32(tick)-info.dwTime) * time.Millisecond
}
