//go:build !windows

package update

import (
	"os"
	"path/filepath"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
)

// activate — InstallDir/current -> versions/{v} symlink'ini ATOMAR almashtiradi
// (yangi symlink yaratib, rename). systemd/launchd har doim current/agent ni ishga tushiradi.
func activate(paths platform.Paths, version string) error {
	link := filepath.Join(paths.InstallDir, "current")
	tmp := link + ".new"
	_ = os.Remove(tmp)
	if err := os.Symlink(filepath.Join(paths.VersionsDir(), version), tmp); err != nil {
		return err
	}
	return os.Rename(tmp, link)
}
