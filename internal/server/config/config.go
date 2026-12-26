// Package config — server sozlamalari: YAML fayl + environment o'zgaruvchilari.
//
// Tartib: avval standart qiymatlar, keyin YAML fayl (masalan /etc/school-server/config.yaml),
// oxirida environment (SCHOOL_*) — environment har doim ustun. Maxfiy qiymatlarni
// (JWT_SECRET, ENROLL_TOKEN, DB paroli) systemd EnvironmentFile orqali berish qulay.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// Listen — Go server tinglaydigan manzil. Tashqariga nginx chiqaradi.
	Listen string `yaml:"listen"`

	DatabaseURL string `yaml:"database_url"`
	// DBMaxConns — PostgreSQL ulanishlari soni (pul). Batch writer + REST uchun 20-50 yetarli.
	DBMaxConns int32  `yaml:"db_max_conns"`
	RedisURL   string `yaml:"redis_url"`

	// JWTSecret — admin panel tokenlari imzosi (kamida 32 belgi).
	JWTSecret string        `yaml:"jwt_secret"`
	JWTTTL    time.Duration `yaml:"jwt_ttl"`

	// EnrollToken — installer bilan tarqatiladi; kompyuterni ro'yxatga olish uchun.
	EnrollToken string `yaml:"enroll_token"`

	// CommandKeyFile — Ed25519 shaxsiy kalit (buyruqlar va uninstall kodlarini imzolaydi).
	CommandKeyFile string `yaml:"command_key_file"`

	// Agentlar: heartbeat intervali (enrollment paytida beriladi, 30..60 s).
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval"`
	// Redis'dagi device:{id}:alive kaliti TTL'i: shuncha vaqt heartbeat kelmasa — "aloqa yo'q".
	AliveTTL time.Duration `yaml:"alive_ttl"`

	UninstallCodeTTL time.Duration `yaml:"uninstall_code_ttl"`

	// Batch writer: hodisalar shuncha vaqtda yoki shuncha to'planganda bitta COPY bilan yoziladi.
	BatchInterval time.Duration `yaml:"batch_interval"`
	BatchSize     int           `yaml:"batch_size"`

	LogLevel string `yaml:"log_level"` // debug | info | warn | error
}

// Defaults — standart qiymatlar.
func Defaults() Config {
	return Config{
		Listen:            "127.0.0.1:5008",
		DatabaseURL:       "postgres://school:school@localhost:5432/school",
		DBMaxConns:        32,
		RedisURL:          "redis://localhost:6379/0",
		JWTTTL:            12 * time.Hour,
		CommandKeyFile:    "/etc/school-server/command.key",
		HeartbeatInterval: 60 * time.Second,
		AliveTTL:          90 * time.Second,
		UninstallCodeTTL:  time.Hour,
		BatchInterval:     time.Second,
		BatchSize:         5000,
		LogLevel:          "info",
	}
}

// Load — YAML fayl (path bo'sh bo'lsa yoki fayl yo'q bo'lsa — o'tkazib yuboriladi) va environment.
// Maxfiy qiymatlar bu yerda tekshirilmaydi (migrate/seed ularga muhtoj emas) — `serve` Validate'ni chaqiradi.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			dec := yaml.NewDecoder(bytes.NewReader(data))
			dec.KnownFields(true) // yozuvdagi xato kalitlarni ushlaydi
			if err := dec.Decode(&cfg); err != nil {
				return cfg, fmt.Errorf("%s: %w", path, err)
			}
		case !errors.Is(err, os.ErrNotExist):
			return cfg, err
		}
	}
	return cfg, cfg.applyEnv()
}

// applyEnv — SCHOOL_<KALIT> o'zgaruvchilari (masalan SCHOOL_DATABASE_URL, SCHOOL_JWT_SECRET).
func (c *Config) applyEnv() error {
	str := map[string]*string{
		"SCHOOL_LISTEN":           &c.Listen,
		"SCHOOL_DATABASE_URL":     &c.DatabaseURL,
		"SCHOOL_REDIS_URL":        &c.RedisURL,
		"SCHOOL_JWT_SECRET":       &c.JWTSecret,
		"SCHOOL_ENROLL_TOKEN":     &c.EnrollToken,
		"SCHOOL_COMMAND_KEY_FILE": &c.CommandKeyFile,
		"SCHOOL_LOG_LEVEL":        &c.LogLevel,
	}
	for name, dst := range str {
		if v, ok := os.LookupEnv(name); ok {
			*dst = v
		}
	}
	dur := map[string]*time.Duration{
		"SCHOOL_JWT_TTL":            &c.JWTTTL,
		"SCHOOL_HEARTBEAT_INTERVAL": &c.HeartbeatInterval,
		"SCHOOL_ALIVE_TTL":          &c.AliveTTL,
		"SCHOOL_BATCH_INTERVAL":     &c.BatchInterval,
	}
	for name, dst := range dur {
		if v, ok := os.LookupEnv(name); ok {
			d, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			*dst = d
		}
	}
	if v, ok := os.LookupEnv("SCHOOL_BATCH_SIZE"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("SCHOOL_BATCH_SIZE: %w", err)
		}
		c.BatchSize = n
	}
	return nil
}

// Validate — serverni ishga tushirishdan oldin: xavfli yoki mantiqsiz qiymatlarni rad etadi.
func (c Config) Validate() error {
	var errs []error
	if len(c.JWTSecret) < 32 || strings.HasPrefix(c.JWTSecret, "change-me") {
		errs = append(errs, errors.New("jwt_secret kamida 32 belgili tasodifiy qator bo'lishi kerak (openssl rand -hex 32)"))
	}
	if len(c.EnrollToken) < 16 || strings.HasPrefix(c.EnrollToken, "change-me") {
		errs = append(errs, errors.New("enroll_token kamida 16 belgili tasodifiy qator bo'lishi kerak (openssl rand -hex 24)"))
	}
	if c.HeartbeatInterval < 30*time.Second || c.HeartbeatInterval > 60*time.Second {
		errs = append(errs, errors.New("heartbeat_interval 30s..60s oralig'ida bo'lishi kerak"))
	}
	if c.AliveTTL <= c.HeartbeatInterval {
		errs = append(errs, errors.New("alive_ttl heartbeat_interval'dan katta bo'lishi kerak"))
	}
	if c.BatchSize < 1 || c.BatchInterval <= 0 {
		errs = append(errs, errors.New("batch_size va batch_interval musbat bo'lishi kerak"))
	}
	return errors.Join(errs...)
}
