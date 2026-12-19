package buffer

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T, maxBytes int64) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "b.db"), maxBytes, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAppendReadDelete(t *testing.T) {
	s := open(t, 1<<20)
	now := time.Now()
	for i := 0; i < 5; i++ {
		if err := s.Append(Normal, now, []byte{byte('a' + i)}); err != nil {
			t.Fatal(err)
		}
	}

	recs, _ := s.ReadAfter(0, 3, 1<<20)
	if len(recs) != 3 || string(recs[0].Payload) != "a" {
		t.Fatalf("kutilgan 3 ta yozuv 'a' dan, keldi: %+v", recs)
	}
	// Kursor: oxirgi o'qilgandan keyingilar
	rest, _ := s.ReadAfter(recs[2].Key, 10, 1<<20)
	if len(rest) != 2 || string(rest[0].Payload) != "d" {
		t.Fatalf("kursor noto'g'ri ishladi: %+v", rest)
	}

	_ = s.Delete([]uint64{recs[0].Key, recs[1].Key})
	if n, _, _ := s.Stats(); n != 3 {
		t.Fatalf("delete'dan keyin 3 ta qolishi kerak edi, %d", n)
	}
}

func TestReadAfterRespectsByteLimitButReturnsAtLeastOne(t *testing.T) {
	s := open(t, 1<<20)
	big := bytes.Repeat([]byte("x"), 1000)
	_ = s.Append(Normal, time.Now(), big)
	_ = s.Append(Normal, time.Now(), big)

	recs, _ := s.ReadAfter(0, 10, 10)
	if len(recs) != 1 {
		t.Fatalf("limitdan katta bo'lsa ham bittasi qaytishi kerak, %d", len(recs))
	}
}

func TestPruneKeepsCriticalAndDropsOldLowFirst(t *testing.T) {
	s := open(t, 9*1+9*1+100) // taxminan 2 ta kichik yozuv sig'adi
	now := time.Now()
	_ = s.Append(Critical, now, []byte("power-on"))
	_ = s.Append(Low, now, bytes.Repeat([]byte("l"), 60))
	_ = s.Append(Normal, now, bytes.Repeat([]byte("n"), 60))
	_ = s.Append(Critical, now.Add(-60*24*time.Hour), []byte("old-critical")) // eski, lekin critical

	if _, err := s.Prune(now); err != nil {
		t.Fatal(err)
	}
	recs, _ := s.ReadAfter(0, 10, 1<<20)
	var got []string
	for _, r := range recs {
		got = append(got, string(r.Payload[:1]))
	}
	// Low o'chishi kerak; critical'lar qolishi kerak
	for _, r := range recs {
		if r.Priority == Low {
			t.Fatalf("Low yozuv o'chmadi: %v", got)
		}
	}
	critical := 0
	for _, r := range recs {
		if r.Priority == Critical {
			critical++
		}
	}
	if critical != 2 {
		t.Fatalf("ikkala critical yozuv qolishi kerak edi: %v", got)
	}
}

func TestPruneDropsOldNonCritical(t *testing.T) {
	s := open(t, 1<<20)
	old := time.Now().Add(-31 * 24 * time.Hour)
	_ = s.Append(Normal, old, []byte("old"))
	_ = s.Append(Critical, old, []byte("keep"))

	n, _ := s.Prune(time.Now())
	if n != 1 {
		t.Fatalf("1 ta eski yozuv o'chishi kerak edi, %d", n)
	}
}
