// Package ipc — komponentlar orasidagi lokal aloqa.
//
//	Helper    --(named pipe / unix socket)-->  Collector   : dastur ishlatilishi
//	Collector --(named pipe / unix socket)-->  Guardian    : qat'iy belgilangan buyruqlar
//
// Windows'da pipe'lar ACL bilan himoyalangan: Guardian pipe'iga faqat Collector
// service account'i yoza oladi; Helper pipe'iga — faqat interaktiv foydalanuvchilar.
// Xabarlar — bitta qatorli JSON (newline bilan ajratilgan).
package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"
)

// Endpoint nomlari
const (
	HelperEndpoint   = "helper"
	GuardianEndpoint = "guardian"
)

// Guardian qabul qiladigan buyruqlar — QAT'IY RO'YXAT.
// Ixtiyoriy buyruq yoki fayl yo'li qabul qilinmaydi (spec 3.2).
const (
	CmdStatus       = "status"             // Guardian holati + to'plangan xabarnomalar
	CmdApplyUpdate  = "apply_update"       // staging'dagi versiyani tekshirib o'rnatish
	CmdHardware     = "hardware_inventory" // Linux/macOS: root huquqi kerak
	CmdUserSoftware = "user_software"      // Windows: HKEY_USERS o'qish uchun SYSTEM kerak
)

// MaxMessageSize — bitta xabar hajmi chegarasi (ishonchsiz manbadan himoya).
const MaxMessageSize = 1 << 20

type Request struct {
	Cmd     string `json:"cmd"`
	Version string `json:"version,omitempty"` // faqat apply_update uchun; regex bilan tekshiriladi
}

type Response struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Notice — Guardian'ning Collector orqali serverga yetkaziladigan xabari.
type Notice struct {
	Type string         `json:"type"` // tamper | update_status
	TS   time.Time      `json:"ts"`
	Data map[string]any `json:"data"`
}

// GuardianStatus — `status` buyrug'iga javob.
type GuardianStatus struct {
	CurrentVersion string   `json:"current_version"`
	Notices        []Notice `json:"notices"`
}

// OKResponse — data'ni JSON qilib muvaffaqiyatli javob yasaydi.
func OKResponse(data any) Response {
	if data == nil {
		return Response{OK: true}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Response{Error: err.Error()}
	}
	return Response{OK: true, Data: raw}
}

// Call — bitta so'rov yuborib, javobini oladi.
func Call(ctx context.Context, endpoint string, req Request, timeout time.Duration) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn, err := Dial(ctx, endpoint)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.NewDecoder(io.LimitReader(conn, 64*MaxMessageSize)).Decode(&resp); err != nil {
		return Response{}, err
	}
	if !resp.OK {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// Handler — so'rovga javob beruvchi funksiya.
type Handler func(ctx context.Context, req Request) Response

// Serve — har ulanishda bitta so'rov o'qib, javob beradi va ulanishni yopadi.
// ctx bekor qilinganda listener yopiladi va funksiya qaytadi.
func Serve(ctx context.Context, l net.Listener, handle Handler, log *slog.Logger) error {
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Warn("ipc accept xatosi", "err", err)
			time.Sleep(time.Second)
			continue
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
			var req Request
			if err := json.NewDecoder(io.LimitReader(conn, MaxMessageSize)).Decode(&req); err != nil {
				return
			}
			_ = json.NewEncoder(conn).Encode(handle(ctx, req))
		}()
	}
}

// LineReader — oqimdan cheklangan uzunlikdagi JSON qatorlarni o'qish (Helper oqimi uchun).
func LineReader(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), MaxMessageSize)
	return sc
}
