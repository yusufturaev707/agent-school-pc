package config

import (
	"os"
	"path/filepath"
	"testing"
)

func valid() Config {
	c := Defaults()
	c.ServerURL = "https://monitoring.example.uz"
	c.WSURL = "wss://monitoring.example.uz/ws/agent"
	c.DeviceID = "dev-1"
	return c
}

func TestLoadRestoresFromBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := Save(path, valid()); err != nil {
		t.Fatal(err)
	}
	if _, restored, err := Load(path); err != nil || restored {
		t.Fatalf("birinchi o'qish: restored=%v err=%v", restored, err)
	}

	// Kimdir faylni buzdi
	_ = os.WriteFile(path, []byte("server_url: [buzuq"), 0o600)
	cfg, restored, err := Load(path)
	if err != nil || !restored || cfg.DeviceID != "dev-1" {
		t.Fatalf(".bak dan tiklanishi kerak edi: restored=%v err=%v", restored, err)
	}
	// Asosiy fayl ham tuzatilgan bo'lishi kerak
	if _, restored, _ := Load(path); restored {
		t.Fatal("tiklangandan keyin fayl yana buzuq")
	}
}

func TestUnknownFieldIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	_ = os.WriteFile(path, []byte("server_ulr: https://typo\n"), 0o600)
	if _, _, err := Load(path); err == nil {
		t.Fatal("noma'lum kalit xato berishi kerak edi")
	}
}

func TestApplyRemoteAllowsOnlyWhitelistedFields(t *testing.T) {
	c := valid()
	next, err := c.ApplyRemote(map[string]any{"heartbeat_interval_sec": float64(45), "log_level": "debug"})
	if err != nil || next.HeartbeatIntervalSec != 45 || next.LogLevel != "debug" {
		t.Fatalf("ruxsat etilgan o'zgarish qo'llanmadi: %v", err)
	}
	if _, err := c.ApplyRemote(map[string]any{"server_url": "https://evil.example"}); err == nil {
		t.Fatal("server_url masofadan o'zgarmasligi kerak")
	}
	if _, err := c.ApplyRemote(map[string]any{"heartbeat_interval_sec": float64(5)}); err == nil {
		t.Fatal("chegaradan tashqari qiymat rad etilishi kerak")
	}
	if _, err := c.ApplyRemote(map[string]any{"heartbeat_interval_sec": float64(120)}); err == nil {
		t.Fatal("60 soniyadan katta heartbeat rad etilishi kerak (server 90 s da ulanishni yopadi)")
	}
}

func TestWSURLFor(t *testing.T) {
	got, err := WSURLFor("https://monitoring.example.uz/")
	if err != nil || got != "wss://monitoring.example.uz/ws/agent" {
		t.Fatalf("WSURLFor: %q %v", got, err)
	}
	if _, err := WSURLFor("ftp://x"); err == nil {
		t.Fatal("https bo'lmagan manzil rad etilishi kerak")
	}
}
