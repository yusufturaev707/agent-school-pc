package ipc

import (
	"context"
	"fmt"
	"net"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
)

func pipeName(endpoint string) string { return `\\.\pipe\SchoolAgent.` + endpoint }

// Listen — ACL bilan himoyalangan named pipe ochadi.
//
// SDDL qisqacha: SY = SYSTEM, BA = Administrators, IU = interaktiv foydalanuvchilar,
// GA = to'liq huquq, GRGW = o'qish+yozish. "D:P" — meros olinmaydigan (protected) DACL.
func Listen(endpoint string) (net.Listener, error) {
	self, err := currentUserSID()
	if err != nil {
		return nil, err
	}

	var sddl string
	switch endpoint {
	case GuardianEndpoint:
		// Guardian (SYSTEM) tinglaydi; yozishga faqat Collector account'i ruxsat etiladi.
		collector := collectorSID(self)
		sddl = fmt.Sprintf("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;%s)(A;;GRGW;;;%s)", self, collector)
	case HelperEndpoint:
		// Collector tinglaydi; har qanday interaktiv (tizimga kirgan) foydalanuvchining Helper'i yoza oladi.
		sddl = fmt.Sprintf("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;%s)(A;;GRGW;;;IU)", self)
	default:
		return nil, fmt.Errorf("noma'lum endpoint: %s", endpoint)
	}

	return winio.ListenPipe(pipeName(endpoint), &winio.PipeConfig{
		SecurityDescriptor: sddl,
		InputBufferSize:    64 * 1024,
		OutputBufferSize:   64 * 1024,
	})
}

func Dial(ctx context.Context, endpoint string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, pipeName(endpoint))
}

var procGetNamedPipeClientSessionID = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeClientSessionId")

// ClientSession — ulangan dastur qaysi Windows seansida ishlayapti (serverning Accept'idan keyin).
func ClientSession(conn net.Conn) (uint32, bool) {
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return 0, false
	}
	var session uint32
	r, _, _ := procGetNamedPipeClientSessionID.Call(pipe.Fd(), uintptr(unsafe.Pointer(&session)))
	return session, r != 0
}

func currentUserSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

// collectorSID — "NT SERVICE\SchoolAgent" virtual account SID'i.
// Service hali o'rnatilmagan bo'lsa (dev rejim) — joriy foydalanuvchi.
func collectorSID(fallback string) string {
	sid, _, _, err := windows.LookupSID("", platform.CollectorAccount)
	if err != nil {
		return fallback
	}
	return sid.String()
}
