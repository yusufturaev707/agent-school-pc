// Package signing — Ed25519 imzolarini tekshirish.
//
// Ikki xil kalit bor:
//  1. Server buyruq kaliti (command key): masofaviy buyruqlar va uninstall kodlari.
//     Public key enrollment paytida serverdan olinadi (keys/command.pub).
//  2. Reliz kaliti (release key): update fayllari. Faqat build serverda turadi,
//     public key binary ichiga build vaqtida yoziladi (version.ReleasePublicKey).
//     Server buzilsa ham, soxta update tarqatib bo'lmaydi.
package signing

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

var ErrBadSignature = errors.New("imzo noto'g'ri")

// ParsePublicKey — base64 (standart) ko'rinishidagi 32 baytlik Ed25519 public key.
func ParsePublicKey(b64 string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("public key base64 emas: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key uzunligi %d, kerak %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// VerifyToken — "base64url(payload).base64url(signature)" formatini tekshiradi
// va imzo to'g'ri bo'lsa payload baytlarini qaytaradi.
// Muhim: JSON faqat imzo tekshirilgandan KEYIN parse qilinadi.
func VerifyToken(token string, pub ed25519.PublicKey) ([]byte, error) {
	payloadB64, sigB64, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return nil, errors.New("format noto'g'ri: '.' yo'q")
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("payload base64url emas: %w", err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, fmt.Errorf("imzo base64url emas: %w", err)
	}
	if !ed25519.Verify(pub, payload, sig) {
		return nil, ErrBadSignature
	}
	return payload, nil
}

// ReleaseMessage — reliz imzosi qo'yiladigan xabar. Versiya va platforma ham
// imzo ichida: imzolangan eski faylni "yangi versiya" deb yuborib bo'lmaydi.
func ReleaseMessage(version, platform, sha256hex string) []byte {
	return []byte(version + "\n" + platform + "\n" + strings.ToLower(sha256hex))
}

// VerifyRelease — update manifestidagi imzoni tekshiradi.
func VerifyRelease(pub ed25519.PublicKey, version, platform, sha256hex, signatureB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil {
		return fmt.Errorf("imzo base64 emas: %w", err)
	}
	if !ed25519.Verify(pub, ReleaseMessage(version, platform, sha256hex), sig) {
		return ErrBadSignature
	}
	return nil
}
