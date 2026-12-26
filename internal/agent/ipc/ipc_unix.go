//go:build !windows

package ipc

import (
	"context"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
)

func socketPath(endpoint string) string {
	return filepath.Join(platform.Get().RunDir, endpoint+".sock")
}

// Listen — unix socket ochadi va huquqlarini sozlaydi:
//
//	guardian.sock: root:school-agent 0660 — faqat collector guruhi yoza oladi
//	helper.sock:   0666 — har qanday tizimga kirgan foydalanuvchining Helper'i
func Listen(endpoint string) (net.Listener, error) {
	path := socketPath(endpoint)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	_ = os.Remove(path) // oldingi ishga tushishdan qolgan fayl
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}

	mode := os.FileMode(0o666)
	if endpoint == GuardianEndpoint {
		mode = 0o660
		if g, err := user.LookupGroup(platform.CollectorAccount); err == nil && os.Geteuid() == 0 {
			gid, _ := strconv.Atoi(g.Gid)
			_ = os.Chown(path, 0, gid)
		}
	}
	if err := os.Chmod(path, mode); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func Dial(ctx context.Context, endpoint string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", socketPath(endpoint))
}

// ClientSession — faqat Windows seanslari uchun.
func ClientSession(net.Conn) (uint32, bool) { return 0, false }
