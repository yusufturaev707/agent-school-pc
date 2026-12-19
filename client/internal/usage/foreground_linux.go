package usage

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Foreground — X11 sessiyasida `xdotool` orqali. Wayland'da aktiv oynani
// tashqi dastur ko'ra olmaydi (xavfsizlik siyosati) — u holda ok = false.
func Foreground() (app, path string, ok bool) {
	out, err := exec.Command("xdotool", "getactivewindow", "getwindowpid").Output()
	if err != nil {
		return "", "", false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return "", "", false
	}
	path, err = os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return "", "", false
	}
	return filepath.Base(path), path, true
}

// IdleTime — `xprintidle` (millisekund). O'rnatilmagan bo'lsa 0 (idle hisoblanmaydi).
func IdleTime() time.Duration {
	out, err := exec.Command("xprintidle").Output()
	if err != nil {
		return 0
	}
	ms, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return time.Duration(ms) * time.Millisecond
}
