package svcrun

import (
	"context"
	"time"

	"golang.org/x/sys/windows/svc"
)

// Power event turlari (WM_POWERBROADCAST)
const (
	pbtAPMSuspend         = 0x4
	pbtAPMResumeSuspend   = 0x7
	pbtAPMResumeAutomatic = 0x12
)

// Run — Windows Service sifatida ishga tushirilgan bo'lsa SCM bilan ishlaydi,
// aks holda (konsoldan debug) oddiy jarayon sifatida.
func Run(name string, fn RunFunc) error {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !isService {
		return runConsole(fn)
	}
	return svc.Run(name, &handler{fn: fn})
}

func systemShuttingDown() bool { return false } // Windows'da SCM o'zi PreShutdown yuboradi

type handler struct{ fn RunFunc }

// Execute — SCM bilan muloqot. Spec 10.1:
//   - Stop        -> SERVICE_STOP_PENDING + wait hint, context cancel, <= 15s
//   - PreShutdown -> "kompyuter o'chirildi" hodisasini aniq yozish uchun ushlanadi
//   - PowerEvent  -> uyqu / uyg'onish
func (h *handler) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPreShutdown | svc.AcceptPowerEvent

	status <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan SystemEvent, 8)
	done := make(chan error, 1)
	go func() { done <- h.fn(ctx, events) }()

	status <- svc.Status{State: svc.Running, Accepts: accepts}

	for {
		select {
		case err := <-done:
			// Dastur o'zi to'xtadi. Xato bo'lsa — nol bo'lmagan exit kod:
			// SCM "failure" deb hisoblaydi va Recovery sozlamasi bo'yicha qayta ishga tushiradi.
			if err != nil {
				return true, 1
			}
			return false, 0

		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus

			case svc.Stop, svc.Shutdown, svc.PreShutdown:
				if c.Cmd != svc.Stop {
					shuttingDown.Store(true) // cancel'dan OLDIN
					events <- Shutdown
				}
				status <- svc.Status{State: svc.StopPending, WaitHint: uint32(StopTimeout / time.Millisecond)}
				cancel()
				select {
				case <-done:
				case <-time.After(StopTimeout):
				}
				return false, 0

			case svc.PowerEvent:
				switch c.EventType {
				case pbtAPMSuspend:
					trySend(events, Suspend)
				case pbtAPMResumeSuspend, pbtAPMResumeAutomatic:
					trySend(events, Resume)
				}
			}
		}
	}
}

func trySend(ch chan<- SystemEvent, ev SystemEvent) {
	select {
	case ch <- ev:
	default:
	}
}
