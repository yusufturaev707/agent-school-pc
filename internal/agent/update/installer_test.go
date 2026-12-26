package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// rig — vaqtinchalik papkadagi Guardian: haqiqiy fayllar va imzolar, xizmat esa soxta.
type rig struct {
	*Installer
	t         *testing.T
	key       ed25519.PrivateKey
	active    string   // xizmat ko'rsatib turgan versiya
	restarts  int      // Collector necha marta qayta ishga tushirildi
	notices   []string // "natija eski->yangi"
	lastCause string
}

// useReleaseKey — binary ichidagi reliz kaliti o'rniga test kaliti.
func useReleaseKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := version.ReleasePublicKey
	version.ReleasePublicKey = protocol.EncodePublicKey(pub)
	t.Cleanup(func() { version.ReleasePublicKey = old })
	return priv
}

func newRig(t *testing.T, current string) *rig {
	t.Helper()
	t.Setenv("SCHOOLAGENT_HOME", t.TempDir())
	r := &rig{t: t, key: useReleaseKey(t), active: current}
	paths := platform.Get()
	if err := paths.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	r.Installer = &Installer{
		Paths: paths, Log: quiet,
		Notify: func(result, from, to, reason string) {
			r.notices = append(r.notices, result+" "+from+"->"+to)
			r.lastCause = reason
		},
		activateFn: func(_ platform.Paths, v string) error { r.active = v; return nil },
		restartFn:  func(string) error { r.restarts++; return nil },
	}
	r.writeVersion(current)
	if err := r.saveState(State{Current: current}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) writeVersion(v string) {
	r.t.Helper()
	dir := filepath.Join(r.Paths.VersionsDir(), v)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, platform.AgentBinary), []byte("agent "+v), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func signedManifest(key ed25519.PrivateKey, v string, bin []byte) Manifest {
	sum := sha256.Sum256(bin)
	m := Manifest{Version: v, Platform: version.Platform(), SHA256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(bin))}
	m.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, protocol.ReleaseMessage(m.Version, m.Platform, m.SHA256)))
	return m
}

// stage — Collector yuklab qo'ygan fayllar. edit manifestni yoki faylni buzishi mumkin.
func (r *rig) stage(v string, edit func(m *Manifest, bin *[]byte)) {
	r.t.Helper()
	bin := []byte("agent " + v)
	m := signedManifest(r.key, v, bin)
	if edit != nil {
		edit(&m, &bin)
	}
	meta, _ := json.Marshal(m)
	base := filepath.Join(r.Paths.StagingDir, "agent-"+v)
	for name, data := range map[string][]byte{base + ".bin": bin, base + ".json": meta} {
		if err := os.WriteFile(name, data, 0o640); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *rig) state() State {
	r.t.Helper()
	st, err := r.LoadState()
	if err != nil {
		r.t.Fatal(err)
	}
	return st
}

func (r *rig) versions() []string {
	entries, _ := os.ReadDir(r.Paths.VersionsDir())
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func (r *rig) health(v string, at time.Time) {
	r.t.Helper()
	data, _ := json.Marshal(map[string]any{"version": v, "last_ok": at})
	if err := os.WriteFile(r.Paths.HealthFile(), data, 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// expire — yangi versiya n vaqt oldin o'rnatilgan deb hisoblanadi.
func (r *rig) expire(d time.Duration) {
	st := r.state()
	st.Pending.Since = time.Now().Add(-d)
	if err := r.saveState(st); err != nil {
		r.t.Fatal(err)
	}
}

func TestApplyInstallsAndConfirms(t *testing.T) {
	r := newRig(t, "1.0.0")
	r.writeVersion("0.9.0") // eskirgan versiya — tozalanishi kerak
	r.stage("1.1.0", nil)
	if err := r.Apply("1.1.0"); err != nil {
		t.Fatal(err)
	}
	st := r.state()
	if r.active != "1.1.0" || r.restarts != 1 || st.Current != "1.1.0" || st.Previous != "1.0.0" || st.Pending == nil {
		t.Fatalf("active=%s restarts=%d state=%+v", r.active, r.restarts, st)
	}
	if got := r.versions(); !slices.Equal(got, []string{"1.0.0", "1.1.0"}) {
		t.Fatalf("versiyalar: %v (joriy va oldingi qolishi kerak)", got)
	}
	if left, _ := os.ReadDir(r.Paths.StagingDir); len(left) != 0 {
		t.Fatalf("staging tozalanmadi: %v", left)
	}
	if !r.RecentlyRestarted() {
		t.Error("watchdog bu to'xtashni tamper deb yozib qo'yadi")
	}

	// Tekshiruv tugamaguncha keyingi versiya o'rnatilmaydi
	r.stage("1.2.0", nil)
	if err := r.Apply("1.2.0"); err == nil {
		t.Fatal("oldingi update tekshirilayotganda yangisi o'rnatildi")
	}

	// Eski versiyaning yoki o'rnatishdan oldingi heartbeat'i tasdiq emas
	r.health("1.0.0", time.Now().Add(time.Minute))
	r.CheckHealth()
	r.health("1.1.0", time.Now().Add(-time.Hour))
	r.CheckHealth()
	if r.state().Pending == nil {
		t.Fatal("yangi versiya heartbeat'siz tasdiqlandi")
	}
	r.health("1.1.0", time.Now().Add(time.Second))
	r.CheckHealth()
	if r.state().Pending != nil || !slices.Equal(r.notices, []string{"installed 1.0.0->1.1.0"}) {
		t.Fatalf("tasdiqlanmadi: %+v %v", r.state(), r.notices)
	}
}

// Staging'ga Collector (kam huquqli) yoza oladi: buzilgan yoki soxta fayl hech qachon ishga tushmasligi kerak.
func TestApplyRejectsUntrustedFiles(t *testing.T) {
	_, stranger, _ := ed25519.GenerateKey(nil)
	cases := map[string]func(m *Manifest, bin *[]byte){
		"fayl almashtirilgan": func(_ *Manifest, bin *[]byte) { *bin = []byte("zararli dastur") },
		"begona kalit":        func(m *Manifest, bin *[]byte) { *m = signedManifest(stranger, m.Version, *bin) },
		"imzo yo'q":           func(m *Manifest, _ *[]byte) { m.Signature = "" },
		"xesh ham almashgan": func(m *Manifest, bin *[]byte) {
			*bin = []byte("zararli dastur")
			m.SHA256 = signedManifest(stranger, m.Version, *bin).SHA256
		},
		"boshqa platforma": func(m *Manifest, _ *[]byte) { m.Platform = "plan9-mips" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, "1.0.0")
			r.stage("1.1.0", edit)
			if err := r.Apply("1.1.0"); err == nil {
				t.Fatal("rad etilishi kerak edi")
			}
			if st := r.state(); r.active != "1.0.0" || r.restarts != 0 || st.Current != "1.0.0" || st.Pending != nil {
				t.Fatalf("joriy versiya o'zgardi: active=%s %+v", r.active, st)
			}
			if got := r.versions(); !slices.Equal(got, []string{"1.0.0"}) {
				t.Fatalf("tekshirilmagan fayl himoyalangan papkada qoldi: %v", got)
			}
			if !slices.Equal(r.notices, []string{"failed 1.0.0->1.1.0"}) {
				t.Fatalf("serverga xabar: %v", r.notices)
			}
		})
	}
}

// Haqiqiy imzolangan eski reliz yangi versiya nomi bilan berilsa (downgrade) ham rad etiladi.
func TestApplyRejectsRenamedOldRelease(t *testing.T) {
	r := newRig(t, "1.0.6")
	r.stage("1.1.0", func(m *Manifest, bin *[]byte) { *m = signedManifest(r.key, "1.0.5", *bin) })
	if err := r.Apply("1.1.0"); err == nil || r.active != "1.0.6" {
		t.Fatalf("eski reliz o'rnatildi: active=%s err=%v", r.active, err)
	}
}

func TestApplyRejectsVersion(t *testing.T) {
	r := newRig(t, "1.2.0")
	for _, v := range []string{"1.2.0", "1.1.9", `..\..\evil`, "../1.3.0", ""} {
		if err := r.Apply(v); err == nil {
			t.Errorf("%q o'rnatildi", v)
		}
	}
	if err := r.Apply("1.3.0"); err == nil { // staging bo'sh
		t.Error("fayl yo'q, lekin xato qaytmadi")
	}
	if r.active != "1.2.0" || r.restarts != 0 {
		t.Fatalf("active=%s restarts=%d", r.active, r.restarts)
	}
}

func TestRollback(t *testing.T) {
	cases := map[string]struct {
		breakIt func(r *rig)
		reason  string
	}{
		"heartbeat kelmadi": {func(r *rig) { r.expire(healthDeadline + time.Second) }, "heartbeat"},
		"uch marta qulash": {func(r *rig) {
			for pid := uint32(100); pid <= 103; pid++ {
				r.ObservePID(pid)
				r.ObservePID(pid) // o'zgarmagan PID qulash emas
				r.ObservePID(0)   // xizmat hozircha ishlamayapti — PID yo'q
			}
		}, "3 marta crash"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, "1.0.0")
			r.stage("1.1.0", nil)
			if err := r.Apply("1.1.0"); err != nil {
				t.Fatal(err)
			}
			r.CheckHealth()
			if r.active != "1.1.0" {
				t.Fatal("muddatidan oldin rollback")
			}
			c.breakIt(r)
			r.CheckHealth()
			st := r.state()
			if r.active != "1.0.0" || r.restarts != 2 || st.Current != "1.0.0" || st.Pending != nil || !slices.Contains(st.BadVersions, "1.1.0") {
				t.Fatalf("active=%s restarts=%d %+v", r.active, r.restarts, st)
			}
			if r.notices[len(r.notices)-1] != "rolled_back 1.1.0->1.0.0" || !strings.Contains(r.lastCause, c.reason) {
				t.Fatalf("xabar: %v (%s)", r.notices, r.lastCause)
			}
			if got := r.versions(); !slices.Equal(got, []string{"1.0.0"}) {
				t.Fatalf("yaroqsiz versiya o'chirilmadi: %v", got)
			}
			// Yaroqsiz versiya qayta-qayta o'rnatilib yurmaydi, tuzatilgani esa o'rnatiladi
			r.stage("1.1.0", nil)
			if err := r.Apply("1.1.0"); err == nil {
				t.Fatal("rollback qilingan versiya yana o'rnatildi")
			}
			r.stage("1.1.1", nil)
			if err := r.Apply("1.1.1"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
