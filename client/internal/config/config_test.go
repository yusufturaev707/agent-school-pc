package config

import (
	"os"
	"path/filepath"
	"testing"
)

func valid() Config {
	c := Defaults()
	c.ServerURL = "https://api.example.uz"
	c.MQTTURL = "ssl://mqtt.example.uz:8883"
	c.DeviceID = "dev-1"
	c.TopicPrefix = "schools/r/d/s/dev-1"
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
}
