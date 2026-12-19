package inventory

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// collectSoftware — /Applications ichidagi .app paketlar va ularning versiyasi.
func collectSoftware(ctx context.Context) ([]Software, error) {
	entries, err := os.ReadDir("/Applications")
	if err != nil {
		return nil, err
	}
	var list []Software
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".app") {
			continue
		}
		plist := filepath.Join("/Applications", e.Name(), "Contents", "Info.plist")
		version, _ := exec.CommandContext(ctx, "plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", plist).Output()
		list = append(list, Software{Name: strings.TrimSuffix(e.Name(), ".app"), Version: strings.TrimSpace(string(version))})
	}
	return list, nil
}

func collectUserSoftware(context.Context) ([]Software, error) { return nil, nil }
