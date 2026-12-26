//go:build !windows

package helper

import "log/slog"

// WatchSessionEnd — Linux/macOS'da seans tugashi SIGTERM bilan keladi (cmd/agent), oyna kerak emas.
func WatchSessionEnd(func(), <-chan struct{}, *slog.Logger) {}
