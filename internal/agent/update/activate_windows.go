package update

import (
	"path/filepath"

	"golang.org/x/sys/windows/svc/mgr"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
)

// activate — Collector service'ining binary yo'lini versions\{v}\agent.exe ga o'zgartiradi.
// Windows'da bu "current" ko'rsatkichi vazifasini bajaradi.
func activate(paths platform.Paths, version string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(platform.CollectorService)
	if err != nil {
		return err
	}
	defer s.Close()

	cfg, err := s.Config()
	if err != nil {
		return err
	}
	cfg.BinaryPathName = CollectorCommandLine(paths, version)
	return s.UpdateConfig(cfg)
}

// CollectorCommandLine — service'ning to'liq buyruq qatori (yo'l qo'shtirnoq ichida).
func CollectorCommandLine(paths platform.Paths, version string) string {
	return `"` + filepath.Join(paths.VersionsDir(), version, platform.AgentBinary) + `" service`
}
