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
	"path/filepath"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

// ErrNotAdmin — installer administrator huquqisiz ishga tushirilgan.
var ErrNotAdmin = errors.New("administrator (root) huquqi kerak. " +
	"Windows: o'rnatuvchini \"Run as administrator\" bilan ishga tushiring; Linux/macOS: sudo")

// writeInitialState — Guardian holat faylini yozadi va xizmat ishga tushiradigan versiyani qaytaradi.
//
// Yangi o'rnatish: joriy versiya = installerdagi versiya.
// Ustidan o'rnatish (yangilash): agent avtomatik yangilanib installerdagidan YANGIROQ versiyaga
// o'tgan bo'lsa va u joyida bo'lsa — o'sha qoladi (installer eski agentga qaytarmaydi).
// Aks holda installerdagi versiya joriy bo'ladi, avvalgisi esa A/B uchun "previous" bo'lib qoladi.
func writeInitialState(paths platform.Paths, agentVersion string) (string, error) {
	st := update.State{Current: agentVersion}
	if data, err := os.ReadFile(paths.GuardianState()); err == nil {
		var old update.State
		if json.Unmarshal(data, &old) == nil {
			st = initialState(old, agentVersion, func(v string) bool {
				_, err := os.Stat(filepath.Join(paths.VersionsDir(), v, platform.AgentBinary))
				return err == nil
			})
		}
	}
	data, _ := json.MarshalIndent(st, "", "  ")
	return st.Current, os.WriteFile(paths.GuardianState(), data, 0o644)
}

func initialState(old update.State, agentVersion string, exists func(string) bool) update.State {
	if update.ValidVersion(old.Current) && update.Newer(old.Current, agentVersion) && exists(old.Current) {
		return old // avtomatik yangilangan versiya qoladi (pending bo'lsa — tekshiruv davom etadi)
	}
	st := update.State{Current: agentVersion, BadVersions: old.BadVersions} // BadVersions saqlanadi
	if old.Current != "" && old.Current != agentVersion && update.ValidVersion(old.Current) && exists(old.Current) {
		st.Previous = old.Current
	}
	return st
}
