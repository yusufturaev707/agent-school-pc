package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcctl"
)

const (
	healthDeadline = 10 * time.Minute // shu vaqt ichida heartbeat bo'lmasa — rollback
	maxCrashes     = 3
	maxBinarySize  = 200 << 20
)

// State — Guardian holat fayli (InstallDir/state.json, faqat admin yoza oladi).
type State struct {
	Current     string   `json:"current"`
	Previous    string   `json:"previous,omitempty"` // A/B: kamida bitta eski versiya saqlanadi
	Pending     *Pending `json:"pending,omitempty"`  // yangi versiya hali "sog'lom" deb tasdiqlanmagan
	BadVersions []string `json:"bad_versions,omitempty"`
}

type Pending struct {
	Version string    `json:"version"`
	From    string    `json:"from"`
	Since   time.Time `json:"since"`
	Crashes int       `json:"crashes"`
	LastPID uint32    `json:"last_pid"`
}

// Installer — Guardian tomoni: o'rnatish, health-check, rollback.
type Installer struct {
	Paths  platform.Paths
	Log    *slog.Logger
	Notify func(result, from, to, reason string) // natijani serverga (Collector orqali) yetkazish

	mu          sync.Mutex
	restartedAt atomic.Int64 // Collector'ni oxirgi marta o'zimiz qayta ishga tushirgan vaqt (UnixNano)

	// Testlar uchun: nil bo'lsa haqiqiy xizmat (SCM / systemd / launchd) bilan ishlanadi.
	activateFn func(platform.Paths, string) error
	restartFn  func(service string) error
}

func (i *Installer) activate(version string) error {
	if i.activateFn != nil {
		return i.activateFn(i.Paths, version)
	}
	return activate(i.Paths, version)
}

// restartGrace — o'zimiz qilgan restart'dan keyin watchdog Collector'ning to'xtaganini
// tamper deb hisoblamaydigan vaqt (to'xtash + ishga tushish shu vaqtga sig'adi).
const restartGrace = time.Minute

// RecentlyRestarted — Collector'ni update/rollback uchun yaqinda o'zimiz qayta ishga tushirdikmi.
// Watchdog shu oraliqda to'xtagan Collector'ni "collector_stopped" deb yozmasligi kerak.
func (i *Installer) RecentlyRestarted() bool {
	return time.Since(time.Unix(0, i.restartedAt.Load())) < restartGrace
}

func (i *Installer) restartCollector() error {
	i.restartedAt.Store(time.Now().UnixNano())
	defer func() { i.restartedAt.Store(time.Now().UnixNano()) }()
	if i.restartFn != nil {
		return i.restartFn(platform.CollectorService)
	}
	return svcctl.Restart(platform.CollectorService)
}

func (i *Installer) LoadState() (State, error) {
	var st State
	data, err := os.ReadFile(i.Paths.GuardianState())
	if err != nil {
		return st, err
	}
	return st, json.Unmarshal(data, &st)
}

func (i *Installer) saveState(st State) error {
	data, _ := json.MarshalIndent(st, "", "  ")
	tmp := i.Paths.GuardianState() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, i.Paths.GuardianState())
}

// Apply — staging'dagi versiyani tekshirib o'rnatadi va Collector'ni qayta ishga tushiradi.
func (i *Installer) Apply(version string) (err error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !ValidVersion(version) {
		return fmt.Errorf("versiya formati noto'g'ri: %q", version)
	}
	st, _ := i.LoadState()
	if st.Pending != nil {
		return errors.New("oldingi update hali tekshirilmoqda")
	}
	if slices.Contains(st.BadVersions, version) {
		return fmt.Errorf("%s avval rollback qilingan — qayta o'rnatilmaydi", version)
	}
	if !Newer(version, st.Current) {
		return fmt.Errorf("%s joriy %s dan yangi emas", version, st.Current)
	}
	defer func() {
		if err != nil {
			i.Notify("failed", st.Current, version, err.Error())
		}
	}()

	// 1) Himoyalangan papkaga NUSXALAYMIZ (staging'ga Collector yoza oladi —
	//    tekshiruvdan keyin faylni almashtirib qo'yish hujumining oldini olish).
	incoming := filepath.Join(i.Paths.VersionsDir(), ".incoming-"+version)
	_ = os.RemoveAll(incoming)
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(incoming) // muvaffaqiyatda rename bo'lgani uchun bo'sh bo'ladi

	binCopy := filepath.Join(incoming, platform.AgentBinary)
	staged := filepath.Join(i.Paths.StagingDir, "agent-"+version)
	if err := copyFile(staged+".bin", binCopy, maxBinarySize); err != nil {
		return fmt.Errorf("binary nusxalash: %w", err)
	}
	if err := copyFile(staged+".json", filepath.Join(incoming, "manifest.json"), 64*1024); err != nil {
		return fmt.Errorf("manifest nusxalash: %w", err)
	}

	// 2) Tekshiruv — faqat NUSXA ustida
	if err := verifyCopy(incoming, binCopy, version); err != nil {
		return err
	}

	// 3) A/B: versions/{v}/ ga ko'chirib, "current" ko'rsatkichini almashtiramiz
	final := filepath.Join(i.Paths.VersionsDir(), version)
	_ = os.RemoveAll(final)
	if err := os.Rename(incoming, final); err != nil {
		return err
	}
	if err := i.activate(version); err != nil {
		return fmt.Errorf("versiyani faollashtirish: %w", err)
	}

	from := st.Current
	st.Previous, st.Current = st.Current, version
	st.Pending = &Pending{Version: version, From: from, Since: time.Now().UTC()}
	if err := i.saveState(st); err != nil {
		return err
	}
	i.Log.Info("update o'rnatildi, collector qayta ishga tushirilmoqda", "from", from, "to", version)
	if err := i.restartCollector(); err != nil {
		i.Log.Error("collector'ni qayta ishga tushirib bo'lmadi", "err", err)
	}

	i.cleanup(st)
	_ = os.Remove(staged + ".bin")
	_ = os.Remove(staged + ".json")
	return nil
}

func verifyCopy(dir, binPath, version string) error {
	var m Manifest
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if m.Version != version {
		return fmt.Errorf("manifest versiyasi %s, kutilgan %s", m.Version, version)
	}
	pub, err := ReleaseKey()
	if err != nil {
		return err
	}
	if err := m.Verify(pub); err != nil {
		return fmt.Errorf("imzo: %w", err)
	}
	sum, err := fileSHA256(binPath)
	if err != nil {
		return err
	}
	if sum != m.SHA256 {
		return fmt.Errorf("SHA-256 mos emas: %s", sum)
	}
	return os.Chmod(binPath, 0o755)
}

// ObservePID — watchdog har tekshiruvda collector PID'ini beradi.
// Tekshiruv davrida PID o'zgarsa — collector qulab, qayta ishga tushgan.
func (i *Installer) ObservePID(pid uint32) {
	i.mu.Lock()
	defer i.mu.Unlock()
	st, err := i.LoadState()
	if err != nil || st.Pending == nil || pid == 0 {
		return
	}
	if st.Pending.LastPID != 0 && pid != st.Pending.LastPID {
		st.Pending.Crashes++
		i.Log.Warn("yangi versiya qayta ishga tushdi", "crashes", st.Pending.Crashes)
	}
	st.Pending.LastPID = pid
	_ = i.saveState(st)
}

// CheckHealth — Guardian har 30 soniyada chaqiradi.
func (i *Installer) CheckHealth() {
	i.mu.Lock()
	defer i.mu.Unlock()
	st, err := i.LoadState()
	if err != nil || st.Pending == nil {
		return
	}
	p := st.Pending

	var health struct {
		Version string    `json:"version"`
		LastOK  time.Time `json:"last_ok"`
	}
	if data, err := os.ReadFile(i.Paths.HealthFile()); err == nil {
		_ = json.Unmarshal(data, &health)
	}

	switch {
	case health.Version == p.Version && health.LastOK.After(p.Since):
		i.Log.Info("yangi versiya sog'lom", "version", p.Version)
		st.Pending = nil
		_ = i.saveState(st)
		i.Notify("installed", p.From, p.Version, "")

	case p.Crashes >= maxCrashes:
		i.rollback(st, fmt.Sprintf("%d marta crash", p.Crashes))

	case time.Since(p.Since) > healthDeadline:
		i.rollback(st, "10 daqiqa ichida muvaffaqiyatli heartbeat bo'lmadi")
	}
}

func (i *Installer) rollback(st State, reason string) {
	p := st.Pending
	i.Log.Error("ROLLBACK", "version", p.Version, "to", st.Previous, "reason", reason)
	if st.Previous == "" {
		i.Log.Error("rollback qilish uchun oldingi versiya yo'q")
		return
	}
	if err := i.activate(st.Previous); err != nil {
		i.Log.Error("rollback: faollashtirish xatosi", "err", err)
		return
	}
	st.BadVersions = append(st.BadVersions, p.Version)
	st.Current, st.Previous, st.Pending = st.Previous, "", nil
	_ = i.saveState(st)
	_ = i.restartCollector()
	_ = os.RemoveAll(filepath.Join(i.Paths.VersionsDir(), p.Version))
	i.Notify("rolled_back", p.Version, st.Current, reason)
}

// cleanup — joriy va oldingi versiyadan boshqalarini o'chiradi.
func (i *Installer) cleanup(st State) {
	entries, _ := os.ReadDir(i.Paths.VersionsDir())
	for _, e := range entries {
		if e.IsDir() && e.Name() != st.Current && e.Name() != st.Previous && ValidVersion(e.Name()) {
			_ = os.RemoveAll(filepath.Join(i.Paths.VersionsDir(), e.Name()))
		}
	}
}

func copyFile(src, dst string, maxSize int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, maxSize+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxSize {
		err = errors.New("fayl juda katta")
	}
	return err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
