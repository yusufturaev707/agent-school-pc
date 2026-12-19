// Package config agent sozlamalarini YAML fayldan o'qiydi va saqlaydi.
//
// Ishonchlilik:
//   - Har muvaffaqiyatli o'qishdan keyin nusxa `config.yaml.bak` ga yoziladi.
//   - Fayl buzilgan bo'lsa (yoki kimdir o'zgartirib yuborgan bo'lsa) agent
//     .bak dan tiklanadi va bu haqda serverga "tamper" hodisasi yuboriladi.
//   - Yozish atomar: avval vaqtinchalik faylga, keyin rename.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

type Config struct {
	ServerURL            string `yaml:"server_url"` // https://monitoring.example.uz (enroll, update, uninstall)
	WSURL                string `yaml:"ws_url"`     // wss://monitoring.example.uz/ws/agent (telemetriya)
	DeviceID             string `yaml:"device_id"`  // enrollment paytida server beradi
	SchoolID             int    `yaml:"school_id"`
	HeartbeatIntervalSec int    `yaml:"heartbeat_interval_sec"` // 30..60
	LogLevel             string `yaml:"log_level"`              // debug | info | warn | error
	UpdateChannel        string `yaml:"update_channel"`         // stable | beta
}

// Defaults — yangi config uchun boshlang'ich qiymatlar.
func Defaults() Config {
	return Config{HeartbeatIntervalSec: 60, LogLevel: "info", UpdateChannel: "stable"}
}

var logLevels = []string{"debug", "info", "warn", "error"}

func (c Config) Validate() error {
	var errs []error
	if _, err := url.ParseRequestURI(c.ServerURL); err != nil || c.ServerURL == "" {
		errs = append(errs, fmt.Errorf("server_url noto'g'ri: %q", c.ServerURL))
	}
	if u, err := url.ParseRequestURI(c.WSURL); err != nil || (u.Scheme != "wss" && u.Scheme != "ws") {
		errs = append(errs, fmt.Errorf("ws_url noto'g'ri (wss://... bo'lishi kerak): %q", c.WSURL))
	}
	if c.DeviceID == "" {
		errs = append(errs, errors.New("device_id bo'sh — agent enroll qilinmagan"))
	}
	// Server 90 soniya xabar kelmasa ulanishni yopadi — heartbeat undan tez-tez bo'lishi shart.
	minHB, maxHB := int(protocol.MinHeartbeat.Seconds()), int(protocol.MaxHeartbeat.Seconds())
	if c.HeartbeatIntervalSec < minHB || c.HeartbeatIntervalSec > maxHB {
		errs = append(errs, fmt.Errorf("heartbeat_interval_sec %d..%d oralig'ida bo'lsin: %d", minHB, maxHB, c.HeartbeatIntervalSec))
	}
	if !slices.Contains(logLevels, c.LogLevel) {
		errs = append(errs, fmt.Errorf("log_level noto'g'ri: %q", c.LogLevel))
	}
	return errors.Join(errs...)
}

// Load config'ni o'qiydi. Asosiy fayl yaroqsiz bo'lsa .bak dan tiklaydi.
// restored = true bo'lsa — tiklash sodir bo'ldi (serverga xabar qilish kerak).
func Load(path string) (cfg Config, restored bool, err error) {
	cfg, err = readFile(path)
	if err == nil {
		_ = writeIfChanged(path+".bak", cfg) // "oxirgi ishlagan nusxa"
		return cfg, false, nil
	}

	bak, bakErr := readFile(path + ".bak")
	if bakErr != nil {
		return Config{}, false, fmt.Errorf("config yaroqsiz (%v), .bak ham yaroqsiz (%v)", err, bakErr)
	}
	if saveErr := Save(path, bak); saveErr != nil {
		return bak, true, fmt.Errorf(".bak dan o'qildi, lekin config'ni qayta yozib bo'lmadi: %w", saveErr)
	}
	return bak, true, nil
}

// Save config'ni atomar yozadi.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return atomicWrite(path, data)
}

// ApplyRemote — server yuborgan qisman o'zgarishlarni qo'llaydi.
// Faqat ruxsat etilgan maydonlar: server manzili yoki device_id kabi narsalarni
// masofadan o'zgartirib bo'lmaydi (xavfsizlik).
func (c Config) ApplyRemote(patch map[string]any) (Config, error) {
	next := c
	for key, value := range patch {
		switch key {
		case "heartbeat_interval_sec":
			n, ok := value.(float64) // JSON raqamlari float64 bo'lib keladi
			if !ok {
				return c, fmt.Errorf("%s raqam bo'lishi kerak", key)
			}
			next.HeartbeatIntervalSec = int(n)
		case "log_level":
			s, _ := value.(string)
			next.LogLevel = s
		case "update_channel":
			s, _ := value.(string)
			next.UpdateChannel = s
		default:
			return c, fmt.Errorf("masofadan o'zgartirib bo'lmaydigan maydon: %s", key)
		}
	}
	return next, next.Validate()
}

func readFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg := Defaults()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // noma'lum kalit — xato (yozuvdagi xatolarni ushlaydi)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("YAML: %w", err)
	}
	return cfg, cfg.Validate()
}

func writeIfChanged(path string, cfg Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return atomicWrite(path, data)
}

func atomicWrite(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // rename muvaffaqiyatli bo'lsa — fayl yo'q, xato e'tiborsiz
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// WSURLFor — server manzilidan agent WebSocket manzilini hosil qiladi (bitta domen):
// https://monitoring.example.uz -> wss://monitoring.example.uz/ws/agent
func WSURLFor(serverURL string) (string, error) {
	u, err := url.Parse(strings.TrimRight(serverURL, "/"))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http": // faqat lokal sinov uchun
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("server manzili https:// bilan boshlanishi kerak: %q", serverURL)
	}
	u.Path += "/ws/agent"
	return u.String(), nil
}
