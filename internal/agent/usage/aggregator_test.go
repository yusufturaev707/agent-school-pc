package usage

import (
	"testing"
	"time"
)

func TestAggregatorMergesSamplesAndSplitsOnAppChange(t *testing.T) {
	var a Aggregator
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	for i := 0; i <= 10; i++ {
		a.Observe(t0.Add(time.Duration(i)*time.Second), "word.exe", `C:\word.exe`, 0)
	}
	for i := 11; i <= 15; i++ {
		a.Observe(t0.Add(time.Duration(i)*time.Second), "chrome.exe", `C:\chrome.exe`, 0)
	}
	got := a.Flush(t0.Add(16 * time.Second))

	if len(got) != 2 || got[0].App != "word.exe" || got[0].Seconds != 10 || got[1].App != "chrome.exe" {
		t.Fatalf("kutilmagan natija: %+v", got)
	}
}

func TestIdleTimeIsNotCounted(t *testing.T) {
	var a Aggregator
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	a.Observe(t0, "game.exe", "", 0)
	a.Observe(t0.Add(3*time.Second), "game.exe", "", 0)
	a.Observe(t0.Add(4*time.Second), "game.exe", "", IdleLimit) // foydalanuvchi ketdi
	got := a.Flush(t0.Add(time.Hour))
	if len(got) != 1 || got[0].Seconds != 3 {
		t.Fatalf("faqat 3 soniya hisoblanishi kerak edi: %+v", got)
	}
}

func TestFlushContinuesLongSession(t *testing.T) {
	// Bitta dastur 60 soniya ochiq; 30-soniyada Flush -> sessiya ikkiga bo'linadi, lekin uzilishsiz
	var a Aggregator
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	for i := 0; i <= 30; i++ {
		a.Observe(t0.Add(time.Duration(i)*time.Second), "app", "", 0)
	}
	first := a.Flush(t0.Add(30 * time.Second))
	for i := 31; i <= 60; i++ {
		a.Observe(t0.Add(time.Duration(i)*time.Second), "app", "", 0)
	}
	second := a.Flush(t0.Add(60 * time.Second))
	if len(first) != 1 || len(second) != 1 || first[0].End != second[0].Start {
		t.Fatalf("sessiya uzluksiz davom etishi kerak edi: %+v %+v", first, second)
	}
}
