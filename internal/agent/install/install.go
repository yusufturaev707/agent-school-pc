// Package install — xizmatlarni o'rnatish, himoyani qo'llash va olib tashlash.
//
// `guardian install` (installer chaqiradi) va `agent uninstall` shu paketdan foydalanadi.
// Guardian ham har 5 daqiqada ApplyProtection'ni qayta chaqirib, kimdir
// o'zgartirib qo'ygan ACL'larni tiklaydi.
package install

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

// ErrNotAdmin — installer administrator huquqisiz ishga tushirilgan.
var ErrNotAdmin = errors.New("administrator (root) huquqi kerak. " +
	"Windows: o'rnatuvchini \"Run as administrator\" bilan ishga tushiring; Linux/macOS: sudo")

// writeInitialState — Guardian holat faylini yaratadi: joriy versiya = o'rnatilgan versiya.
func writeInitialState(paths platform.Paths, agentVersion string) error {
	st := update.State{Current: agentVersion}
	if data, err := os.ReadFile(paths.GuardianState()); err == nil {
		_ = json.Unmarshal(data, &st) // qayta o'rnatish: BadVersions saqlanib qolsin
		st.Current, st.Previous, st.Pending = agentVersion, "", nil
	}
	data, _ := json.MarshalIndent(st, "", "  ")
	return os.WriteFile(paths.GuardianState(), data, 0o644)
}
