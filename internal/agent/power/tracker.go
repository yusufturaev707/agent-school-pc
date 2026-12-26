// Package power — kompyuter qachon yoniq / o'chiq bo'lganini kuzatadi.
//
// Ikki xil ma'lumot chiqaradi:
//
//  1. power hodisalari: boot, shutdown, sleep, wake, agent_start, agent_stop, unclean_shutdown
//  2. uptime bo'laklari: "kompyuter [start, end) oralig'ida yoniq edi".
//     Bo'laklar soatning 5 daqiqalik chegaralarida kesiladi (10:00, 10:05 ...),
//     shuning uchun hech biri yarim tundan oshmaydi va server kunlik yig'indini aniq hisoblaydi.
//
// Uyquni aniqlash — ikki manbadan, qaysi biri oldin kelsa:
//
//   - OS signali: Windows SCM Suspend/Resume yuboradi (svcrun).
//   - Soatlar: har 10 soniyada "shu orada qancha uxladik" hisoblanadi. Linux/macOS'da bu
//     devor soati va monoton soat farqi (monoton soat uyquda to'xtaydi). Windows'da Go'ning
//     monoton soati uyquda ham yuradi, shuning uchun u yerda SleptTotal yordamchisi beriladi.
//
// Windows Fast Startup: "Shut down" aslida gibernatsiya — xizmatlar o'chmaydi, BootTime
// o'zgarmaydi. Tashqaridan bu oddiy uyqu/uyg'onishga o'xshaydi. Shuning uchun uyg'onganda
// hodisa nomi darhol yozilmaydi: FastStartupSince yordamchisi Windows jurnalidan "bu Fast
// Startup edimi?" deb so'raydi va javobga qarab "shutdown + boot" yoki "sleep + wake" yoziladi.
//
// Server esa buni kompyuter yoqilguncha kutib o'tirmasligi kerak. Suspend signali kelganda
// ShutdownRequested yordamchisi "hozirgina o'chirish so'ralganmi?" deb jurnalga qaraydi:
//   - ha  -> "shutdown" hodisasi darhol yoziladi, OnSuspend(shutdown) chaqiriladi;
//   - yo'q -> OnSuspend(sleep), hodisaning o'zi odatdagidek uyg'ongandan keyin yoziladi.
//
// OnSuspend serverga ulanishni shu sabab bilan yopadi, OnResume qayta ulaydi.
package power

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const (
	BucketSize   = 5 * time.Minute
	tickInterval = 10 * time.Second
	sleepGap     = 30 * time.Second
	saveEvery    = 30 * time.Second

	// Uyg'ongandan keyin Windows yuklanish yozuvini shuncha vaqt kutamiz. Yozuv chiqmasa —
	// demak oddiy uyqu edi (uyqudan uyg'onishda Windows bunday yozuv qoldirmaydi).
	bootRecordWait = 2 * time.Minute

	// "Shut down" bosilgandan Suspend signaligacha ko'pi bilan shuncha vaqt o'tadi (dasturlar yopilishi)
	shutdownLookback = 2 * time.Minute
	// Kompyuter muzlashiga atigi 2–4 soniya bor: jurnal shu vaqtda javob bermasa — uyqu deb hisoblaymiz
	shutdownAskTimeout = 1500 * time.Millisecond
	shutdownAskRetry   = 250 * time.Millisecond
	// Suspend signalidan keyin shuncha vaqt o'tib ham kompyuter uxlamagan bo'lsa — uyqu bekor bo'lgan
	suspendAbort = time.Minute
)

// Emitter — hodisani buferga yozuvchi (events.Emitter amalga oshiradi).
type Emitter interface {
	EmitAt(kind string, ts time.Time, payload any)
}

// state — agent qayta ishga tushganda nima bo'lganini bilish uchun diskda saqlanadi.
type state struct {
	BootTime  time.Time `json:"boot_time"`
	LastAlive time.Time `json:"last_alive"` // agent oxirgi marta tirik bo'lgan vaqt
	CleanStop bool      `json:"clean_stop"` // oxirgi to'xtash to'g'ri bo'lganmi
	// SleepingSince — kompyuter shu paytdan beri uxlayapti (uyg'onish hali kelmagan).
	// Uxlab turganda tok o'chsa, keyingi yoqilishda shu vaqt "sleep" deb yoziladi.
	SleepingSince time.Time `json:"sleeping_since,omitempty"`
	// ShutdownWritten — SleepingSince aslida o'chish (Fast Startup) va "shutdown" hodisasi yozilgan.
	ShutdownWritten bool `json:"shutdown_written,omitempty"`
}

type Tracker struct {
	Emit      Emitter
	StatePath string
	BootTime  func() (time.Time, error)
	Log       *slog.Logger
	Now       func() time.Time // testlar uchun almashtiriladi

	// SleptTotal — ixtiyoriy: kompyuter yoqilganidan beri uyquda o'tgan umumiy vaqt.
	// nil bo'lsa — devor soati va monoton soat farqi ishlatiladi (Linux/macOS).
	SleptTotal func() time.Duration
	// FastStartupSince — ixtiyoriy (Windows): `since`dan keyin kompyuter Fast Startup orqali
	// yoqilganmi. known=false — hali noma'lum, keyinroq qayta so'raladi.
	// nil bo'lsa — har bir uyg'onish oddiy "sleep + wake" deb yoziladi.
	FastStartupSince func(since time.Time) (fast, known bool, err error)
	// ShutdownRequested — ixtiyoriy (Windows): shu oraliqda kompyuterni o'chirish so'ralganmi.
	// nil bo'lsa — har bir Suspend signali uyqu deb hisoblanadi.
	ShutdownRequested func(from, to time.Time) (bool, error)

	// OnSuspend — ixtiyoriy: kompyuter hozir uxlaydi yoki o'chadi (reason — protocol.CloseReason*).
	// OnResume — uyg'ondi (yoki uyqu bekor bo'ldi). Ikkalasi ham tez qaytishi kerak.
	OnSuspend func(reason string)
	OnResume  func()

	segStart time.Time // joriy "yoniq" bo'lak boshlanishi
	sleeping bool
	sleptAt  time.Time    // uyqu boshlangan payt (sleeping=true bo'lganda)
	pending  *pendingWake // nomi hali aniqlanmagan uyg'onish
	st       state

	lastTick  time.Time     // oldingi tekshiruv vaqti
	lastSlept time.Duration // oldingi tekshiruvdagi SleptTotal qiymati
	lastSave  time.Time
}

// pendingWake — uyg'onish bo'ldi, lekin u Fast Startup'mi yoki oddiy uyqumi — hali noma'lum.
type pendingWake struct {
	sleptAt, wokeAt time.Time
	deadline        time.Time // shu vaqtgacha javob bo'lmasa — oddiy uyqu deb hisoblanadi
}

func (t *Tracker) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Start — agent ishga tushganda chaqiriladi: yangi yuklanishmi yoki agent qayta ishga tushdimi?
func (t *Tracker) Start() {
	now := t.now()
	prev := t.load()
	boot, err := t.BootTime()
	if err != nil {
		t.Log.Warn("boot vaqtini aniqlab bo'lmadi", "err", err)
		boot = now
	}

	firstRun := prev.BootTime.IsZero()
	newBoot := firstRun || absDuration(boot.Sub(prev.BootTime)) > 2*time.Minute

	switch {
	case firstRun:
		// Agent endigina o'rnatildi: kompyuter qachondan beri yoniqligini taxmin qilmaymiz
		t.power(now, protocol.PowerAgentStart)
		t.segStart = now
	case newBoot:
		switch {
		case prev.ShutdownWritten:
			// Fast Startup bilan o'chirilgan va bu haqda allaqachon yozilgan
		case !prev.SleepingSince.IsZero():
			// Kompyuter uxlab turganida o'chib qolgan (tok o'chdi, batareya tugadi):
			// oxirgi ma'lum holat — uyqu (yoki Fast Startup bilan o'chirish)
			kind := protocol.PowerSleep
			if t.shutdownRequested(prev.SleepingSince) {
				kind = protocol.PowerShutdown
			}
			t.power(prev.SleepingSince, kind)
		case !prev.CleanStop && !prev.LastAlive.IsZero():
			// Oldingi sessiya to'g'ri yopilmagan (tok o'chdi, tugma bosib o'chirildi, crash)
			t.power(prev.LastAlive, protocol.PowerUncleanShutdown)
		}
		t.power(boot, protocol.PowerBoot)
		t.segStart = boot
	default:
		// O'sha yuklanish — faqat agent qayta ishga tushgan (update, crash)
		t.power(now, protocol.PowerAgentStart)
		t.segStart = now
	}

	t.st = state{BootTime: boot, LastAlive: now}
	t.save()
	t.lastTick, t.lastSave = now, now
	if t.SleptTotal != nil {
		t.lastSlept = t.SleptTotal()
	}
}

// Run — Start'dan keyin asosiy sikl. ctx bekor qilinganda yakuniy hodisalarni yozib qaytadi.
func (t *Tracker) Run(ctx context.Context, sys <-chan svcrun.SystemEvent) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	shutdown := false

	for {
		select {
		case <-ctx.Done():
			t.stop(shutdown || svcrun.IsShuttingDown())
			return

		case ev := <-sys:
			switch ev {
			case svcrun.Shutdown:
				shutdown = true
			case svcrun.Suspend:
				t.suspendSignal(t.now())
			case svcrun.Resume:
				t.checkSlept(t.now(), true)
			}

		case <-ticker.C:
			t.tick(t.now())
		}
	}
}

// tick — har 10 soniyada: uyquni tekshirish, tugagan bo'laklarni yuborish, holatni saqlash.
func (t *Tracker) tick(now time.Time) {
	t.checkSlept(now, false)
	t.resolvePending(now, false)
	t.cutBuckets(now)

	t.st.LastAlive = now
	if now.Sub(t.lastSave) >= saveEvery {
		t.save()
		t.lastSave = now
	}
}

// checkSlept — oldingi tekshiruvdan beri kompyuter uxlaganmi? Uxlagan bo'lsa — uyqu va
// uyg'onishni qayd qiladi. OS signali kelmagan bo'lsa ham shu yerda seziladi.
// resumed=true — OS "uyg'ondi" signalini yubordi.
func (t *Tracker) checkSlept(now time.Time, resumed bool) {
	slept := t.sleptSinceLast(now)
	switch {
	case slept > sleepGap:
		t.suspend(now.Round(0).Add(-slept)) // signal kelgan bo'lsa — hech narsa qilmaydi
		t.wake(now)
	case !t.sleeping:
	case resumed:
		t.wake(now) // qisqa uyqu
	case now.Sub(t.sleptAt) > suspendAbort:
		t.cancelSuspend(now)
	}
	// Aks holda: Suspend signali keldi, lekin kompyuter hali muzlamagan. Bu uyg'onish EMAS —
	// muzlashgacha bir necha soniya o'tadi va shu orada navbatdagi tekshiruv ishlab qolishi mumkin.
}

// sleptSinceLast — oldingi chaqiruvdan beri uyquda o'tgan vaqt.
func (t *Tracker) sleptSinceLast(now time.Time) time.Duration {
	var slept time.Duration
	if t.SleptTotal != nil {
		total := t.SleptTotal()
		slept = total - t.lastSlept
		t.lastSlept = total
	} else {
		// Devor soati monoton soatdan ko'proq yurgan bo'lsa — kompyuter uxlagan
		slept = now.Round(0).Sub(t.lastTick.Round(0)) - now.Sub(t.lastTick)
	}
	t.lastTick = now
	return slept
}

// suspendSignal — OS "hozir uxlayman" dedi. Kompyuter bir necha soniyadan keyin muzlaydi, shu
// orada serverga aytishga ulguramiz: bu haqiqiy uyqumi yoki "Shut down" (Fast Startup).
func (t *Tracker) suspendSignal(now time.Time) {
	if slept := t.sleptSinceLast(now); slept > sleepGap {
		// Signal navbatda turganda kompyuter uxlab, uyg'onib ham bo'lgan — serverga aytish kech
		t.suspend(now.Round(0).Add(-slept))
		t.wake(now)
		return
	}
	if t.sleeping {
		return
	}
	t.suspend(now)
	reason := protocol.CloseReasonSleep
	if t.shutdownRequested(now) {
		reason = protocol.CloseReasonShutdown
		t.power(now, protocol.PowerShutdown)
		t.st.ShutdownWritten = true
		t.save()
	}
	if t.OnSuspend != nil {
		t.OnSuspend(reason)
	}
}

// shutdownRequested — `at` atrofida o'chirish so'ralganmi. Yozuv jurnalga biroz kechikib tushishi
// mumkin, shuning uchun bir marta qayta so'raymiz; umumiy kutish shutdownAskTimeout'dan oshmaydi.
func (t *Tracker) shutdownRequested(at time.Time) bool {
	if t.ShutdownRequested == nil {
		return false
	}
	ask := func() bool {
		ok, err := t.ShutdownRequested(at.Add(-shutdownLookback), at.Add(shutdownAskTimeout))
		if err != nil {
			t.Log.Warn("Windows o'chirish yozuvini o'qib bo'lmadi", "err", err)
		}
		return ok
	}
	answer := make(chan bool, 1)
	go func() {
		ok := ask()
		if !ok {
			time.Sleep(shutdownAskRetry)
			ok = ask()
		}
		answer <- ok
	}()
	select {
	case ok := <-answer:
		return ok
	case <-time.After(shutdownAskTimeout):
		return false
	}
}

// suspend — uyqu boshlandi. Hodisa nomi ("sleep" yoki Fast Startup bo'lsa "shutdown")
// uyg'ongandan keyin aniqlanadi, hozircha faqat yoniq bo'lak yopiladi.
func (t *Tracker) suspend(at time.Time) {
	if t.sleeping {
		return
	}
	t.resolvePending(at, true) // oldingi uyg'onish hali aniqlanmagan bo'lsa — hozir yakunlaymiz
	t.closeSegment(at)
	t.sleeping = true
	t.sleptAt = at
	t.st.SleepingSince = at
	t.save() // kompyuter hozir uxlaydi — holat diskda bo'lsin
}

// wake — uyg'onish. Bo'lak darhol davom etadi, hodisa nomi esa resolvePending'da yoziladi.
func (t *Tracker) wake(now time.Time) {
	if !t.sleeping {
		return
	}
	written := t.st.ShutdownWritten
	t.clearSleep()
	t.segStart = now
	if written {
		// "shutdown" o'chish paytida yozilgan edi — endi faqat yoqilganini yozamiz
		t.power(now, protocol.PowerBoot)
		t.st.LastAlive = now
		t.save()
	} else {
		t.pending = &pendingWake{sleptAt: t.sleptAt, wokeAt: now, deadline: now.Add(bootRecordWait)}
		t.resolvePending(now, false)
	}
	t.resumed()
}

// cancelSuspend — Suspend signali kelgan edi, lekin kompyuter uxlamadi (masalan, drayver rad etdi).
func (t *Tracker) cancelSuspend(now time.Time) {
	t.Log.Info("uyqu bekor bo'ldi — kompyuter ishlashda davom etmoqda")
	written := t.st.ShutdownWritten
	t.clearSleep()
	t.segStart = t.sleptAt // yoniq bo'lak uzilmagan
	if written {
		t.segStart = now
		t.power(now, protocol.PowerBoot) // "shutdown" yozib qo'yilgan edi — juftini yopamiz
	}
	t.st.LastAlive = now
	t.save()
	t.resumed()
}

func (t *Tracker) clearSleep() {
	t.sleeping = false
	t.st.SleepingSince = time.Time{}
	t.st.ShutdownWritten = false
}

func (t *Tracker) resumed() {
	if t.OnResume != nil {
		t.OnResume()
	}
}

// resolvePending — kutilayotgan uyg'onish Fast Startup'mi yoki oddiy uyqumi, aniqlaydi va
// tegishli juft hodisani yozadi. force=true — javob kutmasdan hozir yakunlash.
func (t *Tracker) resolvePending(now time.Time, force bool) {
	p := t.pending
	if p == nil {
		return
	}
	fast, known := false, t.FastStartupSince == nil
	if !known {
		var err error
		fast, known, err = t.FastStartupSince(p.sleptAt)
		if err != nil {
			// Jurnalni o'qib bo'lmadi — qayta urinmaymiz, oddiy uyqu deb yozamiz
			t.Log.Warn("Windows yuklanish yozuvini o'qib bo'lmadi", "err", err)
			fast, known = false, true
		}
	}
	if !known && !force && now.Before(p.deadline) {
		return // keyingi tekshiruvda yana so'raymiz
	}

	t.pending = nil
	if fast {
		t.Log.Info("Fast Startup aniqlandi: uyqu emas, o'chirib-yoqish")
		t.power(p.sleptAt, protocol.PowerShutdown)
		t.power(p.wokeAt, protocol.PowerBoot)
	} else {
		t.power(p.sleptAt, protocol.PowerSleep)
		t.power(p.wokeAt, protocol.PowerWake)
	}
}

func (t *Tracker) stop(shutdown bool) {
	now := t.now()
	t.checkSlept(now, false) // uyg'onish signali hali o'qilmagan bo'lishi mumkin
	t.resolvePending(now, true)

	written := t.st.ShutdownWritten // "shutdown" hodisasi Suspend signalida yozilgan
	if t.sleeping {
		// Signal keldi, lekin kompyuter uxlashga ulgurmadi (masalan, gibernatsiya o'rniga
		// to'liq o'chyapti) — shu paytgacha yoniq edi
		t.clearSleep()
		t.segStart = t.sleptAt
	}
	switch {
	case written:
	case shutdown:
		t.closeSegment(now)
		t.power(now, protocol.PowerShutdown)
	default:
		t.closeSegment(now)
		t.power(now, protocol.PowerAgentStop)
	}
	t.st.LastAlive = now
	t.st.CleanStop = true
	t.save()
}

// cutBuckets — segStart'dan `now`gacha to'liq tugagan 5 daqiqalik bo'laklarni yuboradi.
func (t *Tracker) cutBuckets(now time.Time) {
	if t.sleeping {
		return
	}
	for {
		end := t.segStart.Round(0).Truncate(BucketSize).Add(BucketSize)
		if end.After(now.Round(0)) {
			return
		}
		t.uptime(t.segStart, end)
		t.segStart = end
	}
}

// closeSegment — joriy bo'lakni `at` vaqtida yopadi (yarim bo'lak ham yuboriladi).
func (t *Tracker) closeSegment(at time.Time) {
	t.cutBuckets(at)
	if at.Round(0).After(t.segStart.Round(0)) {
		t.uptime(t.segStart, at)
	}
	t.segStart = at
}

func (t *Tracker) uptime(start, end time.Time) {
	t.Emit.EmitAt(protocol.KindUptime, start, protocol.UptimePayload{
		Start: start.Round(0).UTC().Truncate(time.Second),
		End:   end.Round(0).UTC().Truncate(time.Second),
	})
}

func (t *Tracker) power(at time.Time, kind string) {
	t.Log.Info("power hodisasi", "kind", kind, "at", at.Round(0))
	t.Emit.EmitAt(protocol.KindPower, at.Round(0), protocol.PowerPayload{Kind: kind})
}

func (t *Tracker) load() state {
	var s state
	if data, err := os.ReadFile(t.StatePath); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (t *Tracker) save() {
	data, _ := json.Marshal(t.st)
	if err := os.WriteFile(t.StatePath, data, 0o600); err != nil {
		t.Log.Warn("power holatini saqlab bo'lmadi", "err", err)
	}
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
