// Package platform har bir OS uchun fayl yo'llari va service nomlarini beradi.
package platform

import (
	"os"
	"path/filepath"
)

// Paths — agent ishlatadigan barcha papka va fayllar.
type Paths struct {
	InstallDir string // binary'lar: faqat SYSTEM/Administrators yoza oladi
	DataDir    string // ProgramData\SchoolAgent — config shu yerda
	ConfigFile string // config.yaml (collector yoza oladi: masofaviy sozlash uchun)
	KeysDir    string // sertifikatlar va public key'lar — collector faqat o'qiydi
	SecretsDir string // shifrlangan maxfiy ma'lumotlar (device kaliti, token)
	LogDir     string
	StateDir   string // lokal bufer, holat fayllari
	StagingDir string // collector yuklab olgan update fayllari (Guardian tekshiradi)
	RunDir     string // unix socket'lar (Linux/macOS)

	// Dev — SCHOOLAGENT_HOME berilgan: dasturchi o'z kompyuterida admin huquqisiz sinayapti.
	Dev bool
}

// BufferFile — bbolt lokal bufer fayli.
func (p Paths) BufferFile() string { return filepath.Join(p.StateDir, "buffer.db") }

// HealthFile — collector oxirgi muvaffaqiyatli heartbeat vaqtini yozadi; Guardian o'qiydi.
func (p Paths) HealthFile() string { return filepath.Join(p.StateDir, "health.json") }

// HardwareBaseline — o'rnatish paytidagi hardware ro'yxati.
func (p Paths) HardwareBaseline() string { return filepath.Join(p.StateDir, "hardware_baseline.json") }

// GuardianState — update holati (qaysi versiya joriy, qaysi biri oldingi).
func (p Paths) GuardianState() string { return filepath.Join(p.InstallDir, "state.json") }

// VersionsDir — A/B update: versions/{versiya}/agent[.exe]
func (p Paths) VersionsDir() string { return filepath.Join(p.InstallDir, "versions") }

// Get qaytaradi: SCHOOLAGENT_HOME o'rnatilgan bo'lsa — hammasi shu papka ichida
// (dasturchi o'z kompyuterida admin huquqisiz sinashi uchun), aks holda OS standarti.
func Get() Paths {
	if home := os.Getenv("SCHOOLAGENT_HOME"); home != "" {
		return Paths{
			InstallDir: filepath.Join(home, "install"),
			DataDir:    home,
			ConfigFile: filepath.Join(home, "config.yaml"),
			KeysDir:    filepath.Join(home, "keys"),
			SecretsDir: filepath.Join(home, "secrets"),
			LogDir:     filepath.Join(home, "logs"),
			StateDir:   filepath.Join(home, "data"),
			StagingDir: filepath.Join(home, "staging"),
			RunDir:     filepath.Join(home, "run"),
			Dev:        true,
		}
	}
	return defaultPaths()
}

// EnsureDirs ishchi papkalarni yaratadi (mavjud bo'lsa — hech narsa qilmaydi).
func (p Paths) EnsureDirs() error {
	for _, d := range []string{p.DataDir, p.KeysDir, p.SecretsDir, p.LogDir, p.StateDir, p.StagingDir, p.RunDir} {
		if d == "" {
			continue
		}
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	return nil
}
