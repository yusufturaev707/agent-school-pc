package usage

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	quotedValue = regexp.MustCompile(`"[^"]+"="([^"]*)"`)
	hidIdle     = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)
)

// Foreground — `lsappinfo` orqali (maxsus ruxsat talab qilmaydi).
func Foreground() (app, path string, ok bool) {
	asn, err := exec.Command("lsappinfo", "front").Output()
	if err != nil {
		return "", "", false
	}
	out, err := exec.Command("lsappinfo", "info", "-only", "bundlepath", strings.TrimSpace(string(asn))).Output()
	if err != nil {
		return "", "", false
	}
	m := quotedValue.FindStringSubmatch(string(out))
	if len(m) < 2 || m[1] == "" {
		return "", "", false
	}
	return filepath.Base(m[1]), m[1], true
}

// IdleTime — IOHIDSystem'dagi HIDIdleTime (nanosekund).
func IdleTime() time.Duration {
	out, err := exec.Command("ioreg", "-c", "IOHIDSystem", "-d", "4").Output()
	if err != nil {
		return 0
	}
	m := hidIdle.FindStringSubmatch(string(out))
	if len(m) < 2 {
		return 0
	}
	ns, _ := strconv.ParseInt(m[1], 10, 64)
	return time.Duration(ns)
}
