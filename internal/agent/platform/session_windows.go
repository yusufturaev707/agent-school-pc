package platform

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SessionLoggedOn — shu Windows seansida foydalanuvchi hali tizimdami?
// Hisobdan chiqilganda yoki kompyuter o'chirilganda seans ro'yxatdan yo'qoladi.
// "Foydalanuvchini almashtirish"da seans Disconnected bo'lib qoladi — foydalanuvchi hali tizimda.
func SessionLoggedOn(session uint32) (bool, error) {
	var info *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &info, &count); err != nil {
		return false, fmt.Errorf("WTSEnumerateSessions: %w", err)
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
	for _, s := range unsafe.Slice(info, count) {
		if s.SessionID == session {
			return s.State == windows.WTSActive || s.State == windows.WTSDisconnected, nil
		}
	}
	return false, nil
}
