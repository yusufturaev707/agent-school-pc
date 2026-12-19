// Package uninstall — boshqariladigan o'chirish (spec 3.4).
//
// Agentni faqat administrator VA markaz ruxsati bilan o'chirish mumkin:
//  1. Administrator huquqi (UAC / sudo).
//  2. Admin paneldan olingan bir martalik, server imzolagan RUXSAT KODI.
//     Kod shu kompyuter uchun va qisqa muddatga (1 soat) beriladi.
//  3. Server kodni "ishlatildi" deb belgilaydi (ikkinchi marta ishlamaydi).
//
// Shundan keyin xizmatlar to'xtatiladi, himoya olinadi va lokal ma'lumotlar tozalanadi.
package uninstall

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
	"strings"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/config"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/install"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/secret"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Run — kodni tekshiradi va agentni olib tashlaydi.
func Run(ctx context.Context, paths platform.Paths, rawCode string, in io.Reader, out io.Writer) error {
	if !platform.IsAdmin() {
		return install.ErrNotAdmin
	}
	cfg, _, err := config.Load(paths.ConfigFile)
	if err != nil {
		return fmt.Errorf("config o'qilmadi: %w", err)
	}

	if rawCode == "" {
		fmt.Fprintf(out, "Kompyuter ID: %s\nAdmin paneldan olingan o'chirish ruxsat kodini kiriting:\n> ", cfg.DeviceID)
		line, _ := bufio.NewReader(in).ReadString('\n')
		rawCode = strings.TrimSpace(line)
	}

	c, err := verify(paths, cfg.DeviceID, rawCode)
	if err != nil {
		return err
	}

	// Server tasdig'i: kod bir martalik. Server javob bersa va rad etsa — to'xtaymiz.
	// Server umuman yetib bo'lmasa (internet yo'q) — imzo va muddat yetarli kafolat.
	token, _ := secret.New(paths.SecretsDir).Get(secret.DeviceToken)
	switch err := confirm(ctx, cfg.ServerURL, string(token), c.Nonce); {
	case errors.Is(err, errRejected):
		return err
	case err != nil:
		fmt.Fprintln(out, "Ogohlantirish: server bilan bog'lanib bo'lmadi —", err)
	}

	fmt.Fprintln(out, "Xizmatlar to'xtatilmoqda va ma'lumotlar tozalanmoqda...")
	if err := install.Teardown(paths); err != nil {
		return fmt.Errorf("tozalashda xato: %w", err)
	}
	fmt.Fprintln(out, "Agent o'chirildi.")
	return nil
}

func verify(paths platform.Paths, deviceID, raw string) (protocol.UninstallPayload, error) {
	var c protocol.UninstallPayload
	pubB64, err := os.ReadFile(filepath.Join(paths.KeysDir, "command.pub"))
	if err != nil {
		return c, fmt.Errorf("server kaliti topilmadi: %w", err)
	}
	pub, err := protocol.ParsePublicKey(string(pubB64))
	if err != nil {
		return c, err
	}
	payload, err := protocol.VerifyToken(raw, pub)
	if err != nil {
		return c, fmt.Errorf("ruxsat kodi yaroqsiz: %w", err)
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, err
	}
	switch {
	case c.T != protocol.SignedUninstall:
		return c, errors.New("bu o'chirish kodi emas")
	case c.DeviceID != deviceID:
		return c, errors.New("kod boshqa kompyuter uchun berilgan")
	case time.Now().Unix() > c.Expires:
		return c, errors.New("kodning muddati o'tgan — yangisini oling")
	}
	return c, nil
}

var errRejected = errors.New("server kodni rad etdi (ishlatilgan yoki bekor qilingan)")

func confirm(ctx context.Context, serverURL, token, nonce string) error {
	body, _ := json.Marshal(map[string]string{"nonce": nonce})
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, serverURL+"/api/agent/uninstall", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return nil
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return errRejected
	default:
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
}
