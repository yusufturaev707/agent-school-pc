// Package version build vaqtida -ldflags orqali to'ldiriladigan qiymatlarni saqlaydi.
//
//	go build -ldflags "-X schoolagent/internal/version.Version=1.2.0 \
//	                   -X schoolagent/internal/version.ReleasePublicKey=<base64>"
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
