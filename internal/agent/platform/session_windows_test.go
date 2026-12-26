package platform

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestSessionLoggedOn(t *testing.T) {
	var own uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &own); err != nil {
		t.Fatal(err)
	}
	if on, err := SessionLoggedOn(own); err != nil || (own != 0 && !on) {
		t.Errorf("joriy seans %d: %v, %v", own, on, err)
	}
	if on, err := SessionLoggedOn(0xFFFF); err != nil || on {
		t.Errorf("yo'q seans: %v, %v", on, err)
	}
}
