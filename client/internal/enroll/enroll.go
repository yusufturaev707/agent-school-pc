// Package enroll — o'rnatish paytida kompyuterni maktabga biriktirish (spec 4).
//
//  1. API'dan Viloyat -> Tuman -> Maktab ro'yxatlari olinadi (hardcode emas) va
//     texnik xodim tanlaydi (yoki --school-id bilan ommaviy o'rnatish).
//  2. Hardware inventari to'planadi, mTLS uchun kalit juftligi va CSR yaratiladi.
//  3. Server unikal device_id, sertifikat va token qaytaradi.
//  4. Hammasi diskka yoziladi: config.yaml, keys/, secrets/, hardware baseline.
//
// Shaxsiy kalit kompyuterdan TASHQARIGA chiqmaydi — serverga faqat CSR yuboriladi.
package enroll

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"schoolagent/internal/config"
	"schoolagent/internal/inventory"
	"schoolagent/internal/platform"
	"schoolagent/internal/secret"
	"schoolagent/internal/version"
)

type Options struct {
	ServerURL string // https://api.example.uz
	Token     string // installer bilan tarqatiladigan enrollment token
	SchoolID  int    // 0 bo'lsa — interaktiv tanlov
	In        io.Reader
	Out       io.Writer
}

type node struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type enrollResponse struct {
	DeviceID             string `json:"device_id"`
	DeviceToken          string `json:"device_token"`
	TopicPrefix          string `json:"topic_prefix"`
	MQTTURL              string `json:"mqtt_url"`
	CertPEM              string `json:"cert_pem"`
	CAPEM                string `json:"ca_pem"`
	CommandPublicKey     string `json:"command_public_key"`
	HeartbeatIntervalSec int    `json:"heartbeat_interval_sec"`
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func Run(ctx context.Context, paths platform.Paths, opts Options) error {
	if !platform.IsAdmin() {
		return errors.New("enroll administrator (root) huquqi bilan ishga tushirilishi kerak")
	}
	api := &client{base: strings.TrimRight(opts.ServerURL, "/"), token: opts.Token, http: &http.Client{Timeout: 30 * time.Second}}
	in := bufio.NewReader(opts.In)

	schoolID := opts.SchoolID
	if schoolID == 0 {
		var err error
		if schoolID, err = chooseSchool(ctx, api, in, opts.Out); err != nil {
			return err
		}
	}

	fmt.Fprintln(opts.Out, "Hardware inventari to'planmoqda...")
	hardware, err := inventory.CollectHardware(ctx)
	if err != nil {
		fmt.Fprintln(opts.Out, "  ogohlantirish:", err) // qisman ma'lumot bilan davom etamiz
	}

	key, csrPEM, err := newKeyAndCSR()
	if err != nil {
		return err
	}
	hostname, _ := os.Hostname()
	req := map[string]any{
		"school_id": schoolID, "hostname": hostname, "os": osName(), "os_version": platform.OSVersion(),
		"agent_version": version.Version, "csr_pem": csrPEM, "hardware": hardware,
	}
	var resp enrollResponse
	if err := api.do(ctx, http.MethodPost, "/api/agent/enroll", req, &resp); err != nil {
		return fmt.Errorf("enrollment: %w", err)
	}

	if err := save(paths, opts.ServerURL, schoolID, resp, key, hardware); err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "\nTayyor! Kompyuter ro'yxatga olindi.\n  device_id: %s\n  hardware komponentlari: %d ta\n",
		resp.DeviceID, len(hardware))
	return nil
}

// chooseSchool — Viloyat -> Tuman -> Maktab interaktiv tanlovi.
func chooseSchool(ctx context.Context, api *client, in *bufio.Reader, out io.Writer) (int, error) {
	var regions, districts, schools []node
	if err := api.do(ctx, http.MethodGet, "/api/agent/regions", nil, &regions); err != nil {
		return 0, err
	}
	region, err := pick(in, out, "Viloyatni tanlang", regions)
	if err != nil {
		return 0, err
	}
	if err := api.do(ctx, http.MethodGet, fmt.Sprintf("/api/agent/regions/%d/districts", region.ID), nil, &districts); err != nil {
		return 0, err
	}
	district, err := pick(in, out, "Tumanni tanlang", districts)
	if err != nil {
		return 0, err
	}
	if err := api.do(ctx, http.MethodGet, fmt.Sprintf("/api/agent/districts/%d/schools", district.ID), nil, &schools); err != nil {
		return 0, err
	}
	school, err := pick(in, out, "Maktabni tanlang", schools)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(out, "\nTanlandi: %s / %s / %s\n", region.Name, district.Name, school.Name)
	return school.ID, nil
}

func pick(in *bufio.Reader, out io.Writer, title string, items []node) (node, error) {
	if len(items) == 0 {
		return node{}, fmt.Errorf("%s: ro'yxat bo'sh", title)
	}
	fmt.Fprintf(out, "\n%s:\n", title)
	for i, it := range items {
		fmt.Fprintf(out, "  %3d) %s\n", i+1, it.Name)
	}
	for {
		fmt.Fprint(out, "Raqam: ")
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return node{}, err
		}
		n, convErr := strconv.Atoi(strings.TrimSpace(line))
		if convErr == nil && n >= 1 && n <= len(items) {
			return items[n-1], nil
		}
		fmt.Fprintf(out, "1 dan %d gacha raqam kiriting.\n", len(items))
	}
}

func newKeyAndCSR() (*ecdsa.PrivateKey, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	hostname, _ := os.Hostname()
	der, err := x509.CreateCertificateRequest(rand.Reader,
		&x509.CertificateRequest{Subject: pkix.Name{CommonName: hostname}}, key)
	if err != nil {
		return nil, "", err
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), nil
}

func save(paths platform.Paths, serverURL string, schoolID int, r enrollResponse, key *ecdsa.PrivateKey, hw []inventory.Component) error {
	if err := paths.EnsureDirs(); err != nil {
		return err
	}
	// Qayta enroll: eski device'ning bufer va holat fayllari yangi device'ga tegishli emas
	for _, f := range []string{paths.BufferFile(), "power.json", "hardware_last.json", "software_hash", "health.json"} {
		if !filepath.IsAbs(f) {
			f = filepath.Join(paths.StateDir, f)
		}
		_ = os.Remove(f)
	}

	files := map[string]string{
		"ca.crt":      r.CAPEM,
		"device.crt":  r.CertPEM,
		"command.pub": r.CommandPublicKey,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(paths.KeysDir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	store := secret.New(paths.SecretsDir)
	if err := store.Put(secret.DeviceKey, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})); err != nil {
		return fmt.Errorf("device kalitini saqlash: %w", err)
	}
	if err := store.Put(secret.DeviceToken, []byte(r.DeviceToken)); err != nil {
		return fmt.Errorf("tokenni saqlash: %w", err)
	}

	baseline, _ := json.MarshalIndent(hw, "", "  ")
	if err := os.WriteFile(paths.HardwareBaseline(), baseline, 0o640); err != nil {
		return err
	}

	cfg := config.Defaults()
	cfg.ServerURL = strings.TrimRight(serverURL, "/")
	cfg.MQTTURL = r.MQTTURL
	cfg.DeviceID = r.DeviceID
	cfg.SchoolID = schoolID
	cfg.TopicPrefix = r.TopicPrefix
	if r.HeartbeatIntervalSec > 0 {
		cfg.HeartbeatIntervalSec = r.HeartbeatIntervalSec
	}
	return config.Save(paths.ConfigFile, cfg)
}

func (c *client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Enroll-Token", c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return json.Unmarshal(data, out)
}

func osName() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}
