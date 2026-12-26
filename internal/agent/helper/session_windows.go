package helper

import (
	"fmt"
	"log/slog"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Seans tugashini (logoff, "Shut down", "Restart") bilish.
//
// Konsol dasturiga bu haqda CTRL_LOGOFF / CTRL_SHUTDOWN signali keladi, LEKIN dastur user32.dll ni
// yuklagan bo'lsa — kelmaydi: Windows uni oynali dastur deb hisoblaydi. Helper aynan shunday
// (faol oynani user32 orqali o'qiydi). Natijada Windows uni jimgina to'xtatardi, "bye" ketmasdi va
// har bir oddiy o'chirishda Collector "helper_killed" deb ogohlantirardi.
//
// Microsoft tavsiya qilgan yo'l: ko'rinmas oyna ochib, WM_ENDSESSION xabarini kutish.
// https://learn.microsoft.com/windows/console/setconsolectrlhandler

const (
	sessionWindowClass = "SchoolAgentHelperSession"

	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016

	// Windows WM_ENDSESSION'ga javobni ~5 soniya kutadi, keyin jarayonni majburan to'xtatadi.
	endSessionWait = 4 * time.Second
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassEx = user32.NewProc("RegisterClassExW")
	procCreateWindowEx  = user32.NewProc("CreateWindowExW")
	procDefWindowProc   = user32.NewProc("DefWindowProcW")
	procGetMessage      = user32.NewProc("GetMessageW")
	procDispatchMessage = user32.NewProc("DispatchMessageW")
)

type wndClassEx struct {
	size, style            uint32
	wndProc                uintptr
	clsExtra, wndExtra     int32
	instance, icon, cursor uintptr
	background             uintptr
	menuName, className    *uint16
	iconSm                 uintptr
}

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
}

// WatchSessionEnd — seans tugayotganda stop'ni chaqiradi va Helper ishini tugatguncha
// (finished yopilguncha) Windows'ni kuttirib turadi: qolgan ma'lumot va "bye" ulgurib ketadi.
func WatchSessionEnd(stop func(), finished <-chan struct{}, log *slog.Logger) {
	go func() {
		runtime.LockOSThread() // oyna xabarlari faqat uni yaratgan oqimga keladi
		defer runtime.UnlockOSThread()
		if err := sessionWindowLoop(stop, finished); err != nil {
			log.Warn("seans tugashi kuzatilmaydi", "err", err)
		}
	}()
}

func sessionWindowLoop(stop func(), finished <-chan struct{}) error {
	proc := windows.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		switch uint32(msg) {
		case wmQueryEndSession:
			return 1 // qarshilik qilmaymiz; hali bekor bo'lishi mumkin — hech narsa to'xtatmaymiz
		case wmEndSession:
			if wParam != 0 { // 0 — o'chirish bekor qilindi
				stop()
				select {
				case <-finished:
				case <-time.After(endSessionWait):
				}
			}
			return 0
		}
		r, _, _ := procDefWindowProc.Call(hwnd, msg, wParam, lParam)
		return r
	})

	class, _ := windows.UTF16PtrFromString(sessionWindowClass)
	wc := wndClassEx{wndProc: proc, className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}
	// Oddiy (yuqori darajali) oyna, faqat ko'rsatilmaydi. HWND_MESSAGE bo'lmaydi: bunday oynalarga
	// Windows WM_ENDSESSION yubormaydi.
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}

	var m winMsg
	for {
		r, _, err := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return fmt.Errorf("GetMessage: %w", err)
		case 0:
			return nil
		}
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
