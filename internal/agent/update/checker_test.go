package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestCheckerDownloadsOnlySignedNewerRelease(t *testing.T) {
	key := useReleaseKey(t)
	pub, err := ReleaseKey()
	if err != nil {
		t.Fatal(err)
	}
	oldVersion := version.Version
	version.Version = "1.0.0"
	t.Cleanup(func() { version.Version = oldVersion })
	bin := []byte("yangi agent")

	cases := map[string]struct {
		status  int
		edit    func(m *Manifest)
		body    []byte
		applied string
		wantErr bool
	}{
		"yangi versiya":     {status: 200, body: bin, applied: "1.1.0"},
		"yangilanish yo'q":  {status: 204},
		"server xatosi":     {status: 500, wantErr: true},
		"imzo soxta":        {status: 200, body: bin, edit: func(m *Manifest) { m.Version = "1.2.0" }, wantErr: true},
		"joriy versiya":     {status: 200, body: bin, edit: func(m *Manifest) { *m = signedManifest(key, "1.0.0", bin) }},
		"fayl almashgan":    {status: 200, body: []byte("begona fayl"), wantErr: true},
		"fayl kattaroq":     {status: 200, body: append([]byte("yangi agent"), make([]byte, 4096)...), wantErr: true},
		"fayl topilmadi":    {status: 200, body: nil, wantErr: true},
		"fayl yarmida uzil": {status: 200, body: bin[:5], wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/agent.bin" {
					if r.Header.Get("Authorization") != "" {
						t.Error("device token fayl serveriga yuborildi")
					}
					if c.body == nil {
						http.NotFound(w, r)
						return
					}
					_, _ = w.Write(c.body)
					return
				}
				if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Query().Get("channel") != "beta" || r.URL.Query().Get("platform") != version.Platform() {
					t.Errorf("manifest so'rovi noto'g'ri: %s", r.URL)
				}
				if c.status != 200 {
					w.WriteHeader(c.status)
					return
				}
				m := signedManifest(key, "1.1.0", bin)
				if c.edit != nil {
					c.edit(&m)
				}
				m.URL = srv.URL + "/agent.bin"
				_ = json.NewEncoder(w).Encode(m)
			}))
			defer srv.Close()

			applied, dir := "", t.TempDir()
			ch := NewChecker(Checker{
				ServerURL: func() string { return srv.URL }, Channel: func() string { return "beta" }, Token: "tok",
				StagingDir: dir, HTTP: srv.Client(), Log: quiet,
				ApplyUpdate: func(_ context.Context, v string) error { applied = v; return nil },
			})
			err := ch.checkOnce(context.Background(), pub, true)
			if (err != nil) != c.wantErr || applied != c.applied {
				t.Fatalf("err=%v applied=%q", err, applied)
			}
			files, _ := os.ReadDir(dir)
			if c.applied == "" {
				if len(files) != 0 {
					t.Fatalf("staging'da ortiqcha fayl qoldi: %v", files)
				}
				return
			}
			// Guardian aynan shu ikki faylni kutadi (Installer.Apply)
			var m Manifest
			meta, _ := os.ReadFile(filepath.Join(dir, "agent-1.1.0.json"))
			got, _ := os.ReadFile(filepath.Join(dir, "agent-1.1.0.bin"))
			if json.Unmarshal(meta, &m) != nil || m.Verify(pub) != nil || string(got) != string(bin) {
				t.Fatalf("staging: %s / %s", meta, got)
			}
		})
	}
}

func TestReleaseKeyMissingDisablesUpdate(t *testing.T) {
	useReleaseKey(t)
	version.ReleasePublicKey = ""
	if _, err := ReleaseKey(); err == nil {
		t.Fatal("kalitsiz build yangilanishni qabul qilmasligi kerak")
	}
	version.ReleasePublicKey = "buzilgan"
	if _, err := ReleaseKey(); err == nil {
		t.Fatal("yaroqsiz kalit qabul qilindi")
	}
	if protocol.VerifyRelease(nil, "1.0.0", "x", "y", "!!") == nil {
		t.Fatal("imzo base64 emas")
	}
}
