package collector

import (
	"context"
	"errors"
	"testing"
	"time"
)

func no() bool { return false }

func noShutdown(time.Time, time.Time) (bool, error) { return false, nil }

// Foydalanuvchi ishlab turibdi, Helper esa yo'qoldi — bu haqiqiy ogohlantirish.
func TestHelperExitKilled(t *testing.T) {
	h := helperExit{Gone: time.Now(), SessionEnded: no, ShutdownRequested: noShutdown, ShuttingDown: no}
	start := time.Now()
	if got := h.wait(context.Background(), 60*time.Millisecond, 10*time.Millisecond); got != "" {
		t.Errorf("sabab = %q, kutilgan: bo'sh (o'ldirilgan)", got)
	}
	if time.Since(start) < 50*time.Millisecond {
		t.Error("kutish muddatidan oldin xulosa qilindi")
	}
	// Hech narsani bilib bo'lmasa ham (Linux/macOS yoki jurnal o'qilmadi) ogohlantirish yo'qolmaydi
	for name, h := range map[string]helperExit{
		"yordamchilar yo'q": {Gone: time.Now()},
		"jurnal xatosi": {Gone: time.Now(), ShutdownRequested: func(time.Time, time.Time) (bool, error) {
			return true, errors.New("jurnal ochilmadi")
		}},
	} {
		if got := h.wait(context.Background(), 20*time.Millisecond, 5*time.Millisecond); got != "" {
			t.Errorf("%s: sabab = %q", name, got)
		}
	}
}

// Oddiy "Shut down", "Restart" yoki hisobdan chiqish — ogohlantirish yo'q.
func TestHelperExitSessionEnding(t *testing.T) {
	gone := time.Now()

	// Windows Helper'ni seans yopilishidan biroz OLDIN to'xtatadi
	closing := gone.Add(30 * time.Millisecond)
	h := helperExit{Gone: gone, SessionEnded: func() bool { return time.Now().After(closing) }, ShutdownRequested: noShutdown, ShuttingDown: no}
	if got := h.wait(context.Background(), time.Second, 5*time.Millisecond); got != "foydalanuvchi seansi tugadi" {
		t.Errorf("hisobdan chiqish: sabab = %q", got)
	}

	h = helperExit{Gone: gone, SessionEnded: no, ShuttingDown: no, ShutdownRequested: func(from, to time.Time) (bool, error) {
		if d := gone.Sub(from); d != helperShutdownLookback {
			t.Errorf("jurnal %v orqaga qaraldi, kutilgan %v", d, helperShutdownLookback)
		}
		return !to.Before(gone), nil
	}}
	if got := h.wait(context.Background(), time.Second, 5*time.Millisecond); got != "kompyuterni o'chirish so'ralgan" {
		t.Errorf("o'chirish so'ralgan: sabab = %q", got)
	}

	h = helperExit{Gone: gone, ShuttingDown: func() bool { return true }}
	if got := h.wait(context.Background(), time.Second, 5*time.Millisecond); got != "kompyuter o'chyapti" {
		t.Errorf("xizmat to'xtayapti: sabab = %q", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := (helperExit{Gone: gone}).wait(ctx, time.Second, 5*time.Millisecond); got != "collector to'xtayapti" {
		t.Errorf("collector to'xtashi: sabab = %q", got)
	}
}

// Fast Startup: kompyuter kutish o'rtasida muzlab, ertasi kuni davom etdi. Muddat allaqachon
// o'tgan, lekin eski seans yo'q — ogohlantirish chiqmasligi kerak.
func TestHelperExitAfterFastStartup(t *testing.T) {
	h := helperExit{Gone: time.Now().Add(-14 * time.Hour), SessionEnded: func() bool { return true }, ShutdownRequested: noShutdown, ShuttingDown: no}
	if got := h.wait(context.Background(), helperGoneGrace, 5*time.Millisecond); got != "foydalanuvchi seansi tugadi" {
		t.Errorf("sabab = %q", got)
	}
}
