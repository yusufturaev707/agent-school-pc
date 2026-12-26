package update

import (
	"testing"
	"time"
)

func TestRecentlyRestarted(t *testing.T) {
	var i Installer
	if i.RecentlyRestarted() {
		t.Fatal("restart bo'lmagan — watchdog tekshirishi kerak")
	}
	i.restartedAt.Store(time.Now().UnixNano())
	if !i.RecentlyRestarted() {
		t.Fatal("hozirgina restart qilindi — watchdog tamper yozmasligi kerak")
	}
	i.restartedAt.Store(time.Now().Add(-restartGrace - time.Second).UnixNano())
	if i.RecentlyRestarted() {
		t.Fatal("grace o'tdi — watchdog yana tekshirishi kerak")
	}
}
