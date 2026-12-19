package helper

import (
	"errors"

	"golang.org/x/sys/windows"
)

// AcquireSessionLock — bitta sessiyada faqat bitta Helper ishlashini ta'minlaydi.
// "Local\" nomlar fazosi har bir foydalanuvchi sessiyasi uchun alohida.
// Mutex jarayon tugaguncha ushlab turiladi (handle ataylab yopilmaydi).
func AcquireSessionLock() (bool, error) {
	name, _ := windows.UTF16PtrFromString(`Local\SchoolAgentHelper`)
	_, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return false, nil
	}
	return err == nil, err
}
