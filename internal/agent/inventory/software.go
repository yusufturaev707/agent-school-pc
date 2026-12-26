package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Software — o'rnatilgan bitta dastur (protocol bilan bir xil struct).
type Software = protocol.SoftwareItem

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
	// "v2": agent 1.2 dan boshlab hajm, joy va ikonka ham yuboriladi — yangilangan agent
	// ro'yxatni bir marta qayta yuborsin (aks holda xesh o'zgarmagani uchun server eski holatda qoladi).
	h.Write([]byte("v2\n"))
	for _, s := range list {
		h.Write([]byte(s.Name + "|" + s.Version + "|" + s.IconKey + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}
