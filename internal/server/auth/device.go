package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
)

// NewDeviceToken — 32 bayt tasodifiy token (base64url). Agentga bir marta beriladi.
func NewDeviceToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand xato qaytarmaydi (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken — DB'da token emas, uning SHA-256 xeshi saqlanadi (DB o'g'irlansa ham token ochilmaydi).
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// TokenMatches — token xeshi saqlangan xeshga tengmi (doimiy vaqtli taqqoslash).
func TokenMatches(token, storedHash string) bool {
	return subtle.ConstantTimeCompare([]byte(HashToken(token)), []byte(storedHash)) == 1
}

// SecretEqual — ikki maxfiy qatorni doimiy vaqtda taqqoslaydi (masalan X-Enroll-Token).
func SecretEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// RandomString — n bayt tasodifiy qiymat (base64url), masalan nonce uchun.
func RandomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
