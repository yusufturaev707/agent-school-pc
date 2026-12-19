package platform

import (
	"os"
	"path/filepath"
)

const (
	// Service nomlari halol va tushunarli — Windows komponenti sifatida niqoblanmaydi.
	CollectorService = "SchoolAgent"
	GuardianService  = "SchoolGuardian"
	// Collector shu virtual account ostida ishlaydi (administrator emas).
	CollectorAccount = `NT SERVICE\SchoolAgent`

	AgentBinary    = "agent.exe"
	GuardianBinary = "guardian.exe"
)

func defaultPaths() Paths {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	data := filepath.Join(programData, "SchoolAgent")
	return Paths{
		InstallDir: filepath.Join(programFiles, "SchoolAgent"),
		DataDir:    data,
		ConfigFile: filepath.Join(data, "config.yaml"),
		KeysDir:    filepath.Join(data, "keys"),
		SecretsDir: filepath.Join(data, "secrets"),
		LogDir:     filepath.Join(data, "logs"),
		StateDir:   filepath.Join(data, "data"),
		StagingDir: filepath.Join(data, "staging"),
	}
}
