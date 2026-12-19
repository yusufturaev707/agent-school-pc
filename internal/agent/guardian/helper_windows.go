package guardian

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/helper"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

const (
	helperCheckInterval = 10 * time.Second
	// Sessiyada boshqa Helper ishlab turgan bo'lsa (masalan Guardian qayta ishga tushganda
	// oldingisi tirik qolgan), qayta urinishdan oldin shuncha kutamiz.
	alreadyRunningPause = 5 * time.Minute
)

// runHelperLauncher — har bir aktiv foydalanuvchi sessiyasida Helper ishlab turishini ta'minlaydi.
// Helper o'ldirilsa — keyingi tekshiruvda (<= 10s) qayta ishga tushadi.
func runHelperLauncher(ctx context.Context, paths platform.Paths, log *slog.Logger) {
	running := map[uint32]windows.Handle{} // sessiya ID -> Helper jarayoni
	skipUntil := map[uint32]time.Time{}    // sessiyada boshqa Helper ishlab turibdi
	defer func() {
		for _, h := range running {
			windows.CloseHandle(h)
		}
	}()

	t := time.NewTicker(helperCheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}

		active, err := activeSessions()
		if err != nil {
			log.Warn("sessiyalarni o'qib bo'lmadi", "err", err)
			continue
		}
		for _, sid := range active {
			if h, ok := running[sid]; ok {
				if alive(h) {
					continue
				}
				var code uint32
				_ = windows.GetExitCodeProcess(h, &code)
				windows.CloseHandle(h)
				delete(running, sid)
				if code == helper.ExitAlreadyRunning {
					skipUntil[sid] = time.Now().Add(alreadyRunningPause)
				}
			}
			if time.Now().Before(skipUntil[sid]) {
				continue
			}
			exe, err := currentAgentExe(paths)
			if err != nil {
				log.Warn("agent binary topilmadi", "err", err)
				break
			}
			h, err := launchInSession(sid, exe)
			if err != nil {
				log.Warn("helper ishga tushmadi", "session", sid, "err", err)
				continue
			}
			running[sid] = h
			log.Info("helper ishga tushirildi", "session", sid)
		}
	}
}

func currentAgentExe(paths platform.Paths) (string, error) {
	st, err := (&update.Installer{Paths: paths}).LoadState()
	if err != nil {
		return "", err
	}
	return filepath.Join(paths.VersionsDir(), st.Current, platform.AgentBinary), nil
}

// activeSessions — hozir foydalanuvchi o'tirgan (Active) sessiyalar.
func activeSessions() ([]uint32, error) {
	var info *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &info, &count); err != nil {
		return nil, err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))

	var out []uint32
	for _, s := range unsafe.Slice(info, count) {
		if s.State == windows.WTSActive && s.SessionID != 0 {
			out = append(out, s.SessionID)
		}
	}
	return out, nil
}

func alive(h windows.Handle) bool {
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// launchInSession — `agent.exe --helper` ni foydalanuvchi tokeni bilan, uning
// ish stolida, oynasiz (CREATE_NO_WINDOW) ishga tushiradi.
func launchInSession(session uint32, exe string) (windows.Handle, error) {
	var token windows.Token
	if err := windows.WTSQueryUserToken(session, &token); err != nil {
		return 0, fmt.Errorf("WTSQueryUserToken: %w", err)
	}
	defer token.Close()

	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, token, false); err != nil {
		return 0, fmt.Errorf("CreateEnvironmentBlock: %w", err)
	}
	defer windows.DestroyEnvironmentBlock(env)

	cmdline, err := windows.UTF16PtrFromString(`"` + exe + `" --helper`)
	if err != nil {
		return 0, err
	}
	desktop, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktop}
	var pi windows.ProcessInformation

	const flags = windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW
	if err := windows.CreateProcessAsUser(token, nil, cmdline, nil, nil, false, flags, env, nil, &si, &pi); err != nil {
		return 0, fmt.Errorf("CreateProcessAsUser: %w", err)
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}
