package helper

import (
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ownSessionWindow — shu jarayon ochgan oyna. Agent ishlab turgan kompyuterda haqiqiy Helper'ning ham
// xuddi shu nomli oynasi bor: test xabarni unga yuborsa, ishlab turgan Helper'ni to'xtatib qo'yadi.
func ownSessionWindow() uintptr {
	class, _ := windows.UTF16PtrFromString(sessionWindowClass)
	find := user32.NewProc("FindWindowExW")
	for hwnd := uintptr(0); ; {
		hwnd, _, _ = find.Call(0, hwnd, uintptr(unsafe.Pointer(class)), 0)
		if hwnd == 0 {
			return 0
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid); err == nil && pid == windows.GetCurrentProcessId() {
			return hwnd
		}
	}
}

// Windows seansni tugatayotganda yuboradigan xabarlarni o'zimiz yuboramiz.
func TestWatchSessionEnd(t *testing.T) {
	var stopped atomic.Bool
	finished := make(chan struct{})
	WatchSessionEnd(func() {
		stopped.Store(true)
		time.AfterFunc(100*time.Millisecond, func() { close(finished) }) // Helper "bye" yuborib chiqdi
	}, finished, slog.New(slog.NewTextHandler(io.Discard, nil)))

	send := user32.NewProc("SendMessageW")
	var hwnd uintptr
	for i := 0; i < 100 && hwnd == 0; i++ { // oyna alohida oqimda ochiladi
		time.Sleep(10 * time.Millisecond)
		hwnd = ownSessionWindow()
	}
	if hwnd == 0 {
		t.Fatal("oyna ochilmadi")
	}

	if r, _, _ := send.Call(hwnd, wmQueryEndSession, 0, 0); r != 1 {
		t.Errorf("WM_QUERYENDSESSION javobi %d: Helper kompyuterni o'chirishga xalaqit bermasligi kerak", r)
	}
	send.Call(hwnd, wmEndSession, 0, 0) // boshqa dastur o'chirishni bekor qildi
	if stopped.Load() {
		t.Fatal("o'chirish bekor qilinganda Helper to'xtadi")
	}

	send.Call(hwnd, wmEndSession, 1, 0)
	if !stopped.Load() {
		t.Fatal("seans tugaganda Helper to'xtamadi")
	}
	select {
	case <-finished:
	default:
		t.Error("Windows'ga javob Helper ishini tugatishidan oldin qaytdi — \"bye\" ulgurmaydi")
	}
}
