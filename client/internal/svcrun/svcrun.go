// Package svcrun dasturni OS xizmati (Windows Service / systemd / launchd) sifatida
// ishga tushiradi va hayot siklini boshqaradi.
//
// Graceful shutdown qoidasi: barcha goroutine'lar bitta root context'dan
// boshqariladi. To'xtash signali kelsa context bekor qilinadi va dastur
// 15 soniya ichida tugashi kutiladi.
package svcrun

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

// SystemEvent — OS'dan keladigan muhim hodisalar.
type SystemEvent int

const (
	// Shutdown — kompyuter o'chirilmoqda (shunchaki service to'xtatilishidan farqli).
	Shutdown SystemEvent = iota + 1
	// Suspend — uyqu rejimiga o'tmoqda.
	Suspend
	// Resume — uyqudan uyg'ondi.
	Resume
)

// StopTimeout — to'xtash uchun maksimal vaqt (spec: 15 soniyadan oshmasin).
const StopTimeout = 15 * time.Second

var shuttingDown atomic.Bool

// IsShuttingDown — to'xtash sababi kompyuterning o'chishimi (faqat service to'xtatilishi emas)?
// Belgi context bekor qilinishidan OLDIN qo'yiladi, shuning uchun ctx.Done() dan
// keyin o'qilganda qiymat har doim to'g'ri.
func IsShuttingDown() bool { return shuttingDown.Load() }

// RunFunc — asosiy dastur. ctx bekor qilinganda tezda qaytishi kerak.
// events kanalidan Shutdown/Suspend/Resume hodisalari keladi.
type RunFunc func(ctx context.Context, events <-chan SystemEvent) error

// runConsole — oddiy jarayon sifatida (systemd/launchd yoki konsolda debug).
// SIGTERM/SIGINT kelganda context bekor qilinadi.
func runConsole(fn RunFunc) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := make(chan SystemEvent, 8)
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(sigs)

	done := make(chan error, 1)
	go func() { done <- fn(ctx, events) }()

	select {
	case err := <-done:
		return err
	case <-sigs:
		if systemShuttingDown() {
			shuttingDown.Store(true) // cancel'dan OLDIN — dastur uni albatta ko'radi
			events <- Shutdown
		}
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(StopTimeout):
			return errors.New("dastur 15 soniyada to'xtamadi")
		}
	}
}
