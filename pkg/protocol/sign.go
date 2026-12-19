package protocol

// Ed25519 imzolari.
//
// Ikki xil kalit bor:
//  1. Server buyruq kaliti (command key): masofaviy buyruqlar va uninstall kodlari.
//     Server imzolaydi (SignToken), agent tekshiradi (VerifyToken).
//     Public key enrollment paytida serverdan olinadi (keys/command.pub).
//  2. Reliz kaliti (release key): update fayllari. Faqat build kompyuterda turadi,
//     public key binary ichiga build vaqtida yoziladi (version.ReleasePublicKey).
//     Server buzilsa ham, soxta update tarqatib bo'lmaydi.
//
// Token formati: base64url(payload_baytlari) + "." + base64url(imzo).
// Imzo aynan BAYTLAR ustiga qo'yiladi va JSON faqat imzo tekshirilgandan keyin
// parse qilinadi — "kanonik JSON" muammosi umuman yo'q.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var ErrBadSignature = errors.New("imzo noto'g'ri")

// Imzolangan token turlari (payload'dagi "t").
const (
	SignedCommand   = "cmd"
	SignedUninstall = "uninstall"
)

// CommandPayload — `command` xabari ichidagi imzolangan buyruq.
type CommandPayload struct {
	T        string         `json:"t"`   // SignedCommand
	DeviceID string         `json:"d"`   // aynan shu kompyuter uchun
	Cmd      string         `json:"cmd"` // CmdUpdate | CmdConfig | CmdResendInventory
	Args     map[string]any `json:"args,omitempty"`
	Nonce    string         `json:"n"` // qayta yuborishdan (replay) himoya
	Expires  int64          `json:"e"` // unix vaqt
}

// UninstallPayload — admin paneldan olinadigan bir martalik o'chirish ruxsat kodi.
type UninstallPayload struct {
	T        string `json:"t"` // SignedUninstall
	DeviceID string `json:"d"`
	Nonce    string `json:"n"`
	Expires  int64  `json:"e"`
}

// SignToken — payload'ni JSON qilib imzolaydi (server tomoni).
func SignToken(priv ed25519.PrivateKey, payload any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data) + "." +
		base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, data)), nil
}

// EncodePublicKey — public key'ni agentga beriladigan ko'rinishga (standart base64) o'giradi.
func EncodePublicKey(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}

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
