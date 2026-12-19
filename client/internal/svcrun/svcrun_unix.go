//go:build !windows

package svcrun

import (
	"os/exec"
	"runtime"
	"strings"
)

// Run — systemd va launchd dasturni oddiy jarayon sifatida ishga tushiradi,
// to'xtatishda SIGTERM yuboradi (systemd: TimeoutStopSec=15).
func Run(_ string, fn RunFunc) error {
	return runConsole(fn)
}

// systemShuttingDown — SIGTERM kompyuter o'chayotgani uchunmi yoki faqat service to'xtatildimi?
func systemShuttingDown() bool {
	if runtime.GOOS != "linux" {
		return false // macOS: aniqlash ishonchsiz; keyingi yuklanishda "unclean" tekshiruvi to'ldiradi
	}
	out, _ := exec.Command("systemctl", "is-system-running").Output()
	return strings.TrimSpace(string(out)) == "stopping"
}
