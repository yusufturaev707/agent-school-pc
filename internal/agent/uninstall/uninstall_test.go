package uninstall

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestVerifyCode(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	paths := platform.Paths{KeysDir: t.TempDir()}
	good := protocol.UninstallPayload{T: protocol.SignedUninstall, DeviceID: "pc-1", Nonce: "n1", Expires: time.Now().Add(time.Hour).Unix()}
	code := func(k ed25519.PrivateKey, edit func(*protocol.UninstallPayload)) string {
		p := good
		if edit != nil {
			edit(&p)
		}
		s, err := protocol.SignToken(k, p)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	if _, err := verify(paths, "pc-1", code(key, nil)); err == nil {
		t.Fatal("server kaliti yo'q bo'lsa kod qabul qilinmasligi kerak")
	}
	if err := os.WriteFile(filepath.Join(paths.KeysDir, "command.pub"), []byte(protocol.EncodePublicKey(pub)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := verify(paths, "pc-1", code(key, nil)); err != nil || got != good {
		t.Fatalf("to'g'ri kod rad etildi: %+v %v", got, err)
	}
	for name, bad := range map[string]string{
		"bo'sh":              "",
		"begona imzo":        code(stranger, nil),
		"boshqa kompyuter":   code(key, func(p *protocol.UninstallPayload) { p.DeviceID = "pc-2" }),
		"muddati o'tgan":     code(key, func(p *protocol.UninstallPayload) { p.Expires = time.Now().Add(-2 * time.Second).Unix() }),
		"o'chirish uchunmas": code(key, func(p *protocol.UninstallPayload) { p.T = protocol.SignedCommand }),
	} {
		if _, err := verify(paths, "pc-1", bad); err == nil {
			t.Errorf("%s: qabul qilindi", name)
		}
	}
}

// Server rad etsa o'chirish to'xtaydi; server ishlamasa imzoli kod yetarli (internetsiz maktab).
func TestConfirm(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["nonce"] != "n1" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("so'rov: %v %v", body, r.Header)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	for code, want := range map[int]struct{ ok, rejected bool }{
		200: {ok: true}, 401: {rejected: true}, 403: {rejected: true}, 500: {}, 502: {},
	} {
		status = code
		err := confirm(context.Background(), srv.URL, "tok", "n1")
		if (err == nil) != want.ok || errors.Is(err, errRejected) != want.rejected {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
	srv.Close()
	if err := confirm(context.Background(), srv.URL, "tok", "n1"); err == nil || errors.Is(err, errRejected) {
		t.Errorf("server o'chiq: %v", err)
	}
}
