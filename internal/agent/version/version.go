// Package version build vaqtida -ldflags orqali to'ldiriladigan qiymatlarni saqlaydi.
//
//	V=github.com/yusufturaev707/agent-school-pc/internal/agent/version
//	go build -ldflags "-X $V.Version=1.2.0 -X $V.ReleasePublicKey=<base64>" ./cmd/agent
package version

import "runtime"

// Version — agentning joriy versiyasi (semver: 1.2.3).
var Version = "0.0.0-dev"

// ReleasePublicKey — update relizlarini tekshiruvchi Ed25519 public key (base64, 32 bayt).
// Bo'sh bo'lsa, auto-update o'chiq (dev build).
var ReleasePublicKey = ""

// Platform — update manifestidagi platforma nomi: windows-amd64, linux-arm64 ...
func Platform() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}
