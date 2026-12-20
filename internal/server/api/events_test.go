package api

import (
	"testing"
	"time"
)

func TestHistStep(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		15 * time.Minute:   time.Minute,
		time.Hour:          5 * time.Minute,
		9 * time.Hour:      time.Hour,
		48 * time.Hour:     time.Hour,
		7 * 24 * time.Hour: 24 * time.Hour,
	}
	for span, want := range cases {
		if got := histStep(span); got != want {
			t.Errorf("histStep(%v) = %v, kutilgan %v", span, got, want)
		}
	}
}

func TestBucketStart(t *testing.T) {
	// 08:57:31 Toshkent -> 5 daqiqalik ustun 08:55, soatlik 08:00, kunlik 00:00 (Toshkent)
	at := time.Date(2026, 12, 20, 3, 57, 31, 0, time.UTC) // = 08:57:31 +05
	for step, want := range map[time.Duration]string{
		5 * time.Minute: "2026-12-20T08:55:00+05:00",
		time.Hour:       "2026-12-20T08:00:00+05:00",
		24 * time.Hour:  "2026-12-20T00:00:00+05:00",
	} {
		if got := bucketStart(at, step).Format(time.RFC3339); got != want {
			t.Errorf("bucketStart(%v) = %s, kutilgan %s", step, got, want)
		}
	}
}

func TestAlertCursor(t *testing.T) {
	at := time.Date(2026, 12, 20, 3, 57, 31, 123456000, time.UTC)
	c := alertCursor(at, 42)
	got, id, ok := parseAlertCursor(c)
	if !ok || id != 42 || !got.Equal(at) {
		t.Fatalf("kursor %q -> %v %d %v", c, got, id, ok)
	}
	for _, bad := range []string{"", "yomon", "2026-12-20_x", "x_1"} {
		if _, _, ok := parseAlertCursor(bad); ok {
			t.Errorf("%q qabul qilinmasligi kerak", bad)
		}
	}
}

func TestLikePattern(t *testing.T) {
	if got := likePattern(`50%_a\b`); got != `%50\%\_a\\b%` {
		t.Fatalf("likePattern = %q", got)
	}
}
