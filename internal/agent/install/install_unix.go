//go:build !windows

package install

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcctl"
)

// Install — Linux/macOS. Paket (deb/rpm/pkg) fayllarni, systemd unit / launchd plist'larni
// va collector foydalanuvchisini oldindan yaratgan bo'ladi. Bu yerda: "current" symlink,
// holat fayli, huquqlar va xizmatlarni yoqish.
func Install(paths platform.Paths, agentVersion string) error {
	if !platform.IsAdmin() {
		return ErrNotAdmin
	}
	agent := filepath.Join(paths.VersionsDir(), agentVersion, platform.AgentBinary)
	if _, err := os.Stat(agent); err != nil {
		return fmt.Errorf("fayl topilmadi: %s", agent)
	}
	if err := paths.EnsureDirs(); err != nil {
		return err
	}
	current, err := writeInitialState(paths, agentVersion)
	if err != nil {
		return err
	}
	link := filepath.Join(paths.InstallDir, "current")
	_ = os.Remove(link)
	if err := os.Symlink(filepath.Join(paths.VersionsDir(), current), link); err != nil {
		return err
	}
	if err := ApplyProtection(paths); err != nil {
		return err
	}
	return enableServices()
}

func enableServices() error {
	if runtime.GOOS == "linux" {
		if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
			return err
		}
		return exec.Command("systemctl", "enable", "--now",
			platform.GuardianService+".service", platform.CollectorService+".service").Run()
	}
	for _, label := range []string{platform.GuardianService, platform.CollectorService} {
		plist := "/Library/LaunchDaemons/" + label + ".plist"
		_ = exec.Command("launchctl", "bootout", "system/"+label).Run()
		if err := exec.Command("launchctl", "bootstrap", "system", plist).Run(); err != nil {
			return fmt.Errorf("launchctl bootstrap %s: %w", label, err)
		}
	}
	return nil
}

// ApplyProtection — egalik va huquqlar:
//
//	InstallDir  root:root      0755 — binary'larni faqat root o'zgartiradi
//	DataDir     root:collector 0770 — config'ni collector yozadi, boshqalar o'qiy olmaydi
//	KeysDir     root:collector 0750 — collector faqat o'qiydi
//	SecretsDir  collector      0700
//	StateDir, LogDir  collector 0750
func ApplyProtection(paths platform.Paths) error {
	u, err := user.Lookup(platform.CollectorAccount)
	if err != nil {
		return fmt.Errorf("%s foydalanuvchisi yo'q (paket postinst yaratishi kerak): %w", platform.CollectorAccount, err)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)

	var errs []error
	set := func(path string, owner, group int, mode os.FileMode) {
		if _, err := os.Stat(path); err != nil {
			return
		}
		errs = append(errs, os.Chown(path, owner, group), os.Chmod(path, mode))
	}
	set(paths.InstallDir, 0, 0, 0o755)
	set(paths.DataDir, 0, gid, 0o770)
	set(paths.ConfigFile, uid, gid, 0o660)
	set(paths.KeysDir, 0, gid, 0o750)
	set(paths.SecretsDir, uid, gid, 0o700)
	set(paths.StateDir, uid, gid, 0o750)
	set(paths.StagingDir, uid, gid, 0o750)
	set(paths.LogDir, uid, gid, 0o750)
	set(paths.RunDir, uid, gid, 0o755)

	keys, _ := os.ReadDir(paths.KeysDir)
	for _, k := range keys {
		set(filepath.Join(paths.KeysDir, k.Name()), 0, gid, 0o640)
	}
	return errors.Join(errs...)
}

// Teardown — xizmatlarni to'xtatadi va ma'lumotlarni o'chiradi (binary'larni paket menejeri o'chiradi).
func Teardown(paths platform.Paths) error {
	if !platform.IsAdmin() {
		return ErrNotAdmin
	}
	for _, name := range []string{platform.GuardianService, platform.CollectorService} {
		_ = svcctl.Stop(name, 0)
		if runtime.GOOS == "linux" {
			_ = exec.Command("systemctl", "disable", name+".service").Run()
		} else {
			_ = exec.Command("launchctl", "bootout", "system/"+name).Run()
		}
	}
	var errs []error
	for _, dir := range []string{paths.DataDir, paths.StateDir, paths.LogDir, paths.RunDir} {
		errs = append(errs, os.RemoveAll(dir))
	}
	_ = os.Remove(filepath.Join(paths.InstallDir, "current"))
	return errors.Join(errs...)
}

// PrepareUpgrade — Linux/macOS'da paket menejeri (preinst/postinst) xizmatlarni o'zi boshqaradi.
func PrepareUpgrade(platform.Paths) error { return nil }
