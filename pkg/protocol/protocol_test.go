package protocol

import (
	"crypto/ed25519"
	"encoding/json"
	"sort"
	"testing"
	"time"
)

func TestULIDRoundTripAndOrder(t *testing.T) {
	// Generator global holatini tiklaymiz: oldingi chaqiruvlar (go test -count=N) bu
	// vaqtdan keyingi millisekundni eslab qolgan bo'lsa, monotonlik uni oldinga suradi.
	ulidGen.Lock()
	ulidGen.lastMS = 0
	ulidGen.Unlock()
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	ids := []string{newULIDAt(at), newULIDAt(at), newULIDAt(at.Add(time.Millisecond))}
	if !sort.StringsAreSorted(ids) || ids[0] == ids[1] {
		t.Fatalf("ULID'lar monoton o'smayapti: %v", ids)
	}
	for _, id := range ids {
		b, err := ParseULID(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if FormatULID(b) != id {
			t.Fatalf("qayta kodlash mos emas: %s != %s", FormatULID(b), id)
		}
	}
	b, _ := ParseULID(ids[0])
	if !ULIDTime(b).Equal(at) {
		t.Fatalf("ULID vaqti %v, kutilgan %v", ULIDTime(b), at)
	}
	for _, bad := range []string{"", "8ZZZZZZZZZZZZZZZZZZZZZZZZZ", "01JFQ3Z8W6M2N5K7R9T1V3X5Z!", "01JFQ3"} {
		if _, err := ParseULID(bad); err == nil {
			t.Errorf("%q qabul qilinmasligi kerak edi", bad)
		}
	}
}

func TestEncodeDecode(t *testing.T) {
	ev, err := NewEvent(KindPower, time.Now(), PowerPayload{Kind: PowerBoot})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(ev)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := m.(Event)
	if !ok || got.EventID != ev.EventID || got.Kind != KindPower {
		t.Fatalf("decode natijasi noto'g'ri: %#v", m)
	}
	var p PowerPayload
	if err := json.Unmarshal(got.Payload, &p); err != nil || p.Kind != PowerBoot {
		t.Fatalf("payload: %v %v", p, err)
	}

	// Type maydoni Encode'da avtomatik qo'yiladi
	data, _ = Encode(Ack{EventIDs: []string{"a"}})
	if string(data) != `{"type":"ack","event_ids":["a"]}` {
		t.Fatalf("ack JSON: %s", data)
	}
	if _, err := Decode([]byte(`{"type":"nope"}`)); err == nil {
		t.Fatal("noma'lum tur xato berishi kerak")
	}
}

func TestSignToken(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	token, err := SignToken(priv, CommandPayload{T: SignedCommand, DeviceID: "d1", Cmd: CmdUpdate, Nonce: "n", Expires: 1})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := VerifyToken(token, pub)
	if err != nil {
		t.Fatal(err)
	}
	var p CommandPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.Cmd != CmdUpdate || p.DeviceID != "d1" {
		t.Fatalf("payload: %+v %v", p, err)
	}
	other, _, _ := ed25519.GenerateKey(nil)
	if _, err := VerifyToken(token, other); err == nil {
		t.Fatal("boshqa kalit bilan tekshiruv o'tmasligi kerak")
	}
	if pk, err := ParsePublicKey(EncodePublicKey(pub)); err != nil || !pk.Equal(pub) {
		t.Fatalf("public key kodlash: %v", err)
	}
}

func TestHardwareKey(t *testing.T) {
	withSerial := HardwareComponent{Kind: HWRAM, Serial: "S1", Model: "M", Slot: "A"}
	noSerial := HardwareComponent{Kind: HWGPU, Model: "GTX", Slot: "PCI1"}
	if withSerial.Key() != "ram:S1" || noSerial.Key() != "gpu:GTX|PCI1" {
		t.Fatalf("kalitlar: %s %s", withSerial.Key(), noSerial.Key())
	}
}
