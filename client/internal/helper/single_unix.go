//go:build !windows

package helper

// AcquireSessionLock — Linux/macOS'da Helper'ni autostart / LaunchAgent bir marta ishga tushiradi.
func AcquireSessionLock() (bool, error) { return true, nil }
