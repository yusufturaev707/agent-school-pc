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
		case !prev.SleepingSince.IsZero():
			// Kompyuter uxlab turganida o'chib qolgan (tok o'chdi, batareya tugadi):
			// oxirgi ma'lum holat — uyqu
			t.power(prev.SleepingSince, protocol.PowerSleep)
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
				t.suspend(t.now())
			case svcrun.Resume:
				t.checkSlept(t.now())
			}

		case <-ticker.C:
			t.tick(t.now())
		}
	}
}

// tick — har 10 soniyada: uyquni tekshirish, tugagan bo'laklarni yuborish, holatni saqlash.
func (t *Tracker) tick(now time.Time) {
	t.checkSlept(now)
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
func (t *Tracker) checkSlept(now time.Time) {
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

	if slept > sleepGap {
		t.suspend(now.Round(0).Add(-slept)) // signal kelgan bo'lsa — hech narsa qilmaydi
	}
	t.wake(now)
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
	t.sleeping = false
	t.segStart = now
	t.st.SleepingSince = time.Time{}
	t.pending = &pendingWake{sleptAt: t.sleptAt, wokeAt: now, deadline: now.Add(bootRecordWait)}
	t.resolvePending(now, false)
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
	t.resolvePending(now, true)
	if t.sleeping {
		// Uxlab turgan holda to'xtatildi — uyqu hodisasini yo'qotmaymiz
		t.power(t.sleptAt, protocol.PowerSleep)
		t.st.SleepingSince = time.Time{}
	} else {
		t.closeSegment(now)
	}
	if shutdown {
		t.power(now, protocol.PowerShutdown)
	} else {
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
