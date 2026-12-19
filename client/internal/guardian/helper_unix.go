//go:build !windows

package guardian

import (
	"context"
	"log/slog"

	"schoolagent/internal/platform"
)

// runHelperLauncher — Linux/macOS'da Helper'ni OS o'zi ishga tushiradi:
// Linux — /etc/xdg/autostart/school-agent-helper.desktop,
// macOS — LaunchAgent (KeepAlive=true, o'ldirilsa launchd qayta ishga tushiradi).
func runHelperLauncher(ctx context.Context, _ platform.Paths, _ *slog.Logger) {
	<-ctx.Done()
}
