package auth

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestCanSee(t *testing.T) {
	r3, d41, s7 := int16(3), int32(41), int32(7)
	district := User{Level: LevelDistrict, RegionID: &r3, DistrictID: &d41}
	cases := []struct {
		user  User
		path  Path
		level Level
		want  bool
	}{
		{User{Level: LevelRepublic}, Path{RegionID: 9}, LevelRegion, true},
		{district, Path{RegionID: 3, DistrictID: 41}, LevelDistrict, true},
		{district, Path{RegionID: 3, DistrictID: 41, SchoolID: 5}, LevelSchool, true},
		{district, Path{RegionID: 3, DistrictID: 42, SchoolID: 6}, LevelSchool, false}, // qo'shni tuman
		{district, Path{RegionID: 3}, LevelRegion, false},                              // yuqori daraja
		{User{Level: LevelSchool, SchoolID: &s7}, Path{SchoolID: 7}, LevelSchool, true},
		{User{Level: LevelSchool}, Path{SchoolID: 0}, LevelSchool, false}, // school_id NULL — hech narsa
	}
	for i, c := range cases {
		if got := c.user.CanSee(c.path, c.level); got != c.want {
			t.Errorf("%d: CanSee = %v, kutilgan %v", i, got, c.want)
		}
	}
}

func TestJWT(t *testing.T) {
	j := JWT{Secret: []byte("0123456789abcdef0123456789abcdef"), TTL: time.Hour}
	tok, err := j.Issue(42, 3)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := j.Parse(tok); err != nil || c.UserID != 42 || c.Version != 3 {
		t.Fatalf("Parse = %+v, %v", c, err)
	}
	other := JWT{Secret: []byte("boshqa-kalit-boshqa-kalit-boshqa-kalit"), TTL: time.Hour}
	if _, err := other.Parse(tok); err == nil {
		t.Fatal("boshqa kalit bilan imzolangan token qabul qilinmasligi kerak")
	}
	expired := JWT{Secret: j.Secret, TTL: -time.Minute}
	old, _ := expired.Issue(42, 0)
	if _, err := j.Parse(old); err == nil {
		t.Fatal("muddati o'tgan token qabul qilinmasligi kerak")
	}
}

func TestSignerCommand(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	s := NewSigner(priv)
	tok, err := s.Command("dev-1", protocol.CmdConfig, map[string]any{"log_level": "debug"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := protocol.VerifyToken(tok, pub)
	if err != nil {
		t.Fatal(err)
	}
	var c protocol.CommandPayload
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatal(err)
	}
	if c.T != protocol.SignedCommand || c.DeviceID != "dev-1" || c.Cmd != protocol.CmdConfig || c.Nonce == "" {
		t.Fatalf("payload noto'g'ri: %+v", c)
	}
}

func TestKeyPEMRoundTrip(t *testing.T) {
	privPEM, pubB64, err := GenerateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/command.key"
	if err := os.WriteFile(path, privPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSigner(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.PublicKey() != pubB64 {
		t.Fatal("public key mos emas")
	}
}

func TestDeviceToken(t *testing.T) {
	tok := NewDeviceToken()
	if !TokenMatches(tok, HashToken(tok)) || TokenMatches(tok+"x", HashToken(tok)) {
		t.Fatal("TokenMatches noto'g'ri")
	}
}
