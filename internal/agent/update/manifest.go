// Package update — avtomatik yangilanish (spec 10.6).
//
// Mas'uliyat bo'linishi:
//
//	Collector (checker.go): manifestni so'raydi, faylni yuklab oladi (jitter +
//	    tezlik cheklovi), staging papkasiga qo'yadi va Guardian'ga "apply_update" deydi.
//	Guardian (installer.go): faylni HIMOYALANGAN papkaga nusxalaydi, NUSXADA
//	    SHA-256 va Ed25519 imzoni tekshiradi, A/B sxemada o'rnatadi, health-check
//	    qiladi va kerak bo'lsa rollback qiladi.
//
// Collector o'zini o'zi almashtirmaydi va Guardian tarmoqqa chiqmaydi.
package update

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Manifest — server qaytaradigan update ma'lumoti.
type Manifest struct {
	Version   string `json:"version"`
	Platform  string `json:"platform"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Signature string `json:"signature"`
}

var versionRe = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// ValidVersion — versiya faqat "1.2.3" ko'rinishida. Fayl yo'llari versiyadan
// yasalgani uchun bu "../../" kabi hujumlardan ham himoya qiladi.
func ValidVersion(v string) bool { return versionRe.MatchString(v) }

// Verify — imzo, platforma va versiya formatini tekshiradi.
func (m Manifest) Verify(pub ed25519.PublicKey) error {
	if !ValidVersion(m.Version) {
		return fmt.Errorf("versiya formati noto'g'ri: %q", m.Version)
	}
	if m.Platform != version.Platform() {
		return fmt.Errorf("platforma mos emas: %s != %s", m.Platform, version.Platform())
	}
	if len(m.SHA256) != 64 {
		return errors.New("sha256 noto'g'ri")
	}
	return protocol.VerifyRelease(pub, m.Version, m.Platform, m.SHA256, m.Signature)
}

// ReleaseKey — binary ichiga yozilgan reliz public key'i.
func ReleaseKey() (ed25519.PublicKey, error) {
	if version.ReleasePublicKey == "" {
		return nil, errors.New("reliz kaliti yo'q (dev build) — auto-update o'chiq")
	}
	return protocol.ParsePublicKey(version.ReleasePublicKey)
}

// Newer — a versiyasi b dan yangimi? ("1.10.0" > "1.9.3")
func Newer(a, b string) bool {
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parse(v string) [3]int {
	var out [3]int
	for i, p := range strings.SplitN(strings.SplitN(v, "-", 2)[0], ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}
