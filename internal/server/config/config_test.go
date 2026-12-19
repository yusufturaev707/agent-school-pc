package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// deploy/config.example.yaml kod bilan mos bo'lishi shart (noma'lum kalit — xato).
func TestExampleConfig(t *testing.T) {
	cfg, err := Load("../../../deploy/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8080" || cfg.BatchSize != 5000 || cfg.AliveTTL != 90*time.Second {
		t.Fatalf("namunaviy qiymatlar o'qilmadi: %+v", cfg)
	}
	// "change-me" qiymatlari bilan server ishga tushmasligi kerak
	err = cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "jwt_secret") || !strings.Contains(err.Error(), "enroll_token") {
		t.Fatalf("Validate change-me qiymatlarni rad etishi kerak: %v", err)
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("SCHOOL_JWT_SECRET", strings.Repeat("a", 32))
	t.Setenv("SCHOOL_ENROLL_TOKEN", strings.Repeat("b", 24))
	t.Setenv("SCHOOL_HEARTBEAT_INTERVAL", "45s")
	t.Setenv("SCHOOL_BATCH_SIZE", "100")
	cfg, err := Load("../../../deploy/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.HeartbeatInterval != 45*time.Second || cfg.BatchSize != 100 {
		t.Fatalf("environment ustun turmadi: %+v", cfg)
	}
}

func TestValidateRanges(t *testing.T) {
	cfg := Defaults()
	cfg.JWTSecret, cfg.EnrollToken = strings.Repeat("a", 32), strings.Repeat("b", 24)
	cfg.HeartbeatInterval = 2 * time.Minute
	if cfg.Validate() == nil {
		t.Fatal("heartbeat 120s rad etilishi kerak")
	}
	cfg.HeartbeatInterval, cfg.AliveTTL = 60*time.Second, 60*time.Second
	if cfg.Validate() == nil {
		t.Fatal("alive_ttl heartbeat'dan katta bo'lishi kerak")
	}
}

func TestUnknownKeyRejected(t *testing.T) {
	path := t.TempDir() + "/c.yaml"
	if err := writeFile(path, "listen: 127.0.0.1:1\nmqtt_url: x\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("noma'lum kalit (mqtt_url) xato berishi kerak")
	}
}

func writeFile(path, s string) error { return os.WriteFile(path, []byte(s), 0o600) }
