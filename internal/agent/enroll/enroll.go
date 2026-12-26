// Package enroll — o'rnatish paytida kompyuterni maktabga biriktirish (spec 4).
//
//  1. API'dan Viloyat -> Tuman -> Maktab ro'yxatlari olinadi (hardcode emas) va
//     texnik xodim tanlaydi: Windows installerida — oynadagi ro'yxatlardan (wizard.go),
//     Linux/macOS'da — terminalda. Ommaviy o'rnatishda maktab --school-id bilan beriladi.
//  2. Hardware inventari to'planadi va serverga yuboriladi.
//  3. Server unikal device_id va device token qaytaradi.
//  4. Hammasi diskka yoziladi: config.yaml (server va WSS manzili), keys/command.pub,
//     secrets/ (token — shifrlangan), hardware baseline.
package enroll

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/yusufturaev707/agent-school-pc/internal/agent/config"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/secret"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

type Options struct {
	ServerURL string // https://api.example.uz
	Token     string // installer bilan tarqatiladigan enrollment token
	SchoolID  int    // 0 bo'lsa — interaktiv tanlov
	In        io.Reader
	Out       io.Writer
}

var errNotAdmin = errors.New("enroll administrator (root) huquqi bilan ishga tushirilishi kerak")

type node struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type enrollResponse struct {
	DeviceID             string `json:"device_id"`
	DeviceToken          string `json:"device_token"`       // WebSocket auth va REST uchun
	CommandPublicKey     string `json:"command_public_key"` // server buyruqlari imzosini tekshirish uchun
	HeartbeatIntervalSec int    `json:"heartbeat_interval_sec"`
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func newClient(serverURL, token string) *client {
	return &client{base: serverURL, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

// statusError — server so'rovni rad etdi (HTTP kodi bilan).
type statusError struct {
	Method, Path string
	Code         int
	Body         string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Code, e.Body)
}

func Run(ctx context.Context, paths platform.Paths, opts Options) error {
	// Lokal sinov rejimida (SCHOOLAGENT_HOME) hamma fayl dasturchining o'z papkasida — admin shart emas.
	if !paths.Dev && !platform.IsAdmin() {
		return errNotAdmin
	}
	serverURL := strings.TrimRight(opts.ServerURL, "/")
	wsURL, err := config.WSURLFor(serverURL)
	if err != nil {
		return err
	}
	api := newClient(serverURL, opts.Token)
	in := bufio.NewReader(opts.In)

	schoolID := opts.SchoolID
	if schoolID == 0 {
		if schoolID, err = chooseSchool(ctx, api, in, opts.Out); err != nil {
			return err
		}
	}

	fmt.Fprintln(opts.Out, "Hardware inventari to'planmoqda...")
	hardware, err := inventory.CollectHardware(ctx)
	if err != nil {
		fmt.Fprintln(opts.Out, "  ogohlantirish:", err) // qisman ma'lumot bilan davom etamiz
	}

	hostname, _ := os.Hostname()
	req := map[string]any{
		"school_id": schoolID, "hostname": hostname, "os": osName(), "os_version": platform.OSVersion(),
		"agent_version": version.Version, "hardware": hardware, "hardware_caps": protocol.HardwareCaps,
	}
	var resp enrollResponse
	if err := api.do(ctx, http.MethodPost, "/api/agent/enroll", req, &resp); err != nil {
		return fmt.Errorf("enrollment: %w", err)
	}

	if err := save(paths, serverURL, wsURL, schoolID, resp, hardware); err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "\nTayyor! Kompyuter ro'yxatga olindi.\n  device_id: %s\n  hardware komponentlari: %d ta\n",
		resp.DeviceID, len(hardware))
	return nil
}

func (c *client) regions(ctx context.Context) ([]node, error) {
	return c.list(ctx, "/api/agent/regions")
}

func (c *client) districts(ctx context.Context, region int) ([]node, error) {
	return c.list(ctx, fmt.Sprintf("/api/agent/regions/%d/districts", region))
}

func (c *client) schools(ctx context.Context, district int) ([]node, error) {
	return c.list(ctx, fmt.Sprintf("/api/agent/districts/%d/schools", district))
}

func (c *client) list(ctx context.Context, path string) ([]node, error) {
	var out []node
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	sortNatural(out)
	return out, nil
}

// chooseSchool — Viloyat -> Tuman -> Maktab interaktiv tanlovi.
func chooseSchool(ctx context.Context, api *client, in *bufio.Reader, out io.Writer) (int, error) {
	regions, err := api.regions(ctx)
	if err != nil {
		return 0, err
	}
	region, err := pick(in, out, "Viloyatni tanlang", regions)
	if err != nil {
		return 0, err
	}
	districts, err := api.districts(ctx, region.ID)
	if err != nil {
		return 0, err
	}
	district, err := pick(in, out, "Tumanni tanlang", districts)
	if err != nil {
		return 0, err
	}
	schools, err := api.schools(ctx, district.ID)
	if err != nil {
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

func save(paths platform.Paths, serverURL, wsURL string, schoolID int, r enrollResponse, hw []inventory.Component) error {
	if _, err := protocol.ParsePublicKey(r.CommandPublicKey); err != nil {
		return fmt.Errorf("server bergan command_public_key yaroqsiz: %w", err)
	}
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

	if err := os.WriteFile(filepath.Join(paths.KeysDir, "command.pub"), []byte(r.CommandPublicKey), 0o644); err != nil {
		return err
	}
	if err := secret.New(paths.SecretsDir).Put(secret.DeviceToken, []byte(r.DeviceToken)); err != nil {
		return fmt.Errorf("tokenni saqlash: %w", err)
	}

	baseline, _ := json.MarshalIndent(hw, "", "  ")
	if err := os.WriteFile(paths.HardwareBaseline(), baseline, 0o640); err != nil {
		return err
	}

	cfg := config.Defaults()
	cfg.ServerURL = serverURL
	cfg.WSURL = wsURL
	cfg.DeviceID = r.DeviceID
	cfg.SchoolID = schoolID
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
		return &statusError{Method: method, Path: path, Code: resp.StatusCode, Body: strings.TrimSpace(string(data))}
	}
	return json.Unmarshal(data, out)
}

func osName() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}
