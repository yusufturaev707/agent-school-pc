package auth

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Signer — server buyruqlari va uninstall kodlarini Ed25519 bilan imzolaydi.
// Agent faqat shu kalitning public qismi (command.pub) bilan tasdiqlangan buyruqni bajaradi.
type Signer struct {
	key ed25519.PrivateKey
}

// LoadSigner — PEM (PKCS#8) faylidan Ed25519 shaxsiy kalitni o'qiydi (`school-server keygen` yaratadi).
func LoadSigner(path string) (*Signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("command kaliti: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("command kaliti: PEM topilmadi")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("command kaliti: %w", err)
	}
	ed, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("command kaliti Ed25519 bo'lishi kerak")
	}
	return &Signer{key: ed}, nil
}

// NewSigner — testlar uchun.
func NewSigner(key ed25519.PrivateKey) *Signer { return &Signer{key: key} }

// PublicKey — agentga enrollment paytida beriladi (xom 32 bayt, standart base64).
func (s *Signer) PublicKey() string {
	return protocol.EncodePublicKey(s.key.Public().(ed25519.PublicKey))
}

// Command — imzolangan buyruq. Agent device_id, muddat va nonce'ni tekshiradi.
func (s *Signer) Command(deviceID, cmd string, args map[string]any, ttl time.Duration) (string, error) {
	return protocol.SignToken(s.key, protocol.CommandPayload{
		T: protocol.SignedCommand, DeviceID: deviceID, Cmd: cmd, Args: args,
		Nonce: RandomString(9), Expires: time.Now().Add(ttl).Unix(),
	})
}

// Uninstall — bir martalik o'chirish ruxsat kodi.
func (s *Signer) Uninstall(deviceID, nonce string, expires time.Time) (string, error) {
	return protocol.SignToken(s.key, protocol.UninstallPayload{
		T: protocol.SignedUninstall, DeviceID: deviceID, Nonce: nonce, Expires: expires.Unix(),
	})
}

// GenerateKeyPEM — yangi Ed25519 kalit: shaxsiy qismi PEM (PKCS#8), public qismi base64.
func GenerateKeyPEM() (privPEM []byte, pubB64 string, err error) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), protocol.EncodePublicKey(pub), nil
}
