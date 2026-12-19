package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// Software — o'rnatilgan bitta dastur.
type Software struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher"`
	InstalledOn string `json:"installed_on"`
}

// CollectSoftware — tizim bo'yicha o'rnatilgan dasturlar (oddiy huquq yetarli).
func CollectSoftware(ctx context.Context) ([]Software, error) {
	return collectSoftware(ctx)
}

// CollectUserSoftware — foydalanuvchi profiliga o'rnatilgan dasturlar (Windows: HKEY_USERS).
// SYSTEM huquqi kerak, shuning uchun faqat Guardian chaqiradi.
func CollectUserSoftware(ctx context.Context) ([]Software, error) {
	return collectUserSoftware(ctx)
}

// Normalize — dublikatlarni olib tashlaydi va tartiblaydi (xesh barqaror bo'lishi uchun).
func Normalize(list []Software) []Software {
	seen := map[string]bool{}
	out := make([]Software, 0, len(list))
	for _, s := range list {
		s.Name, s.Version = strings.TrimSpace(s.Name), strings.TrimSpace(s.Version)
		key := strings.ToLower(s.Name) + "|" + s.Version
		if s.Name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name)+out[i].Version < strings.ToLower(out[j].Name)+out[j].Version
	})
	return out
}

// Hash — ro'yxat o'zgarganini bilish uchun. Faqat xesh o'zgarsa serverga snapshot yuboriladi.
func Hash(list []Software) string {
	h := sha256.New()
	for _, s := range list {
		h.Write([]byte(s.Name + "|" + s.Version + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}
