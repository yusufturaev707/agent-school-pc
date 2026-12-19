package protocol

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestVerifyToken(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	payload := []byte(`{"t":"uninstall","d":"dev-1"}`)
	token := base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, payload))

	got, err := VerifyToken(token, pub)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("to'g'ri token rad etildi: %v", err)
	}

	// Payload o'zgartirilsa — imzo mos kelmaydi
	tampered := base64.RawURLEncoding.EncodeToString([]byte(`{"t":"uninstall","d":"dev-2"}`)) + token[len(token)-86-1:]
	if _, err := VerifyToken(tampered, pub); err == nil {
		t.Fatal("o'zgartirilgan token qabul qilindi")
	}
}

func TestVerifyRelease(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	sha := "ab12"
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, ReleaseMessage("1.2.0", "windows-amd64", sha)))

	if err := VerifyRelease(pub, "1.2.0", "windows-amd64", sha, sig); err != nil {
		t.Fatal(err)
	}
	// Xuddi shu imzo boshqa versiya uchun ishlamasligi kerak
	if err := VerifyRelease(pub, "9.9.9", "windows-amd64", sha, sig); err == nil {
		t.Fatal("imzo boshqa versiyaga mos keldi")
	}
}
