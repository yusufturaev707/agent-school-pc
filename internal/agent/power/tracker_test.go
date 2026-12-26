package power

import (
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

type recorded struct {
	typ  string
	ts   time.Time
	data any
}

type fakeEmitter struct{ events []recorded }

func (f *fakeEmitter) EmitAt(typ string, ts time.Time, data any) {
	f.events = append(f.events, recorded{typ, ts, data})
}

func (f *fakeEmitter) kinds() []string {
	var out []string
	for _, e := range f.events {
		if e.typ == "power" {
			out = append(out, e.data.(protocol.PowerPayload).Kind)
		}
	}
	return out
}

func newTracker(t *testing.T, em *fakeEmitter, boot time.Time, now *time.Time) *Tracker {
	return &Tracker{
		Emit:      em,
		StatePath: filepath.Join(t.TempDir(), "power.json"),
		BootTime:  func() (time.Time, error) { return boot, nil },
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:       func() time.Time { return *now },
	}
}

func TestUptimeIsCutOnFiveMinuteBoundaries(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 10, 2, 0, 0, time.UTC)
	tr := newTracker(t, em, now.Add(-time.Hour), &now)
	tr.Start() // birinchi ishga tushish -> segStart = 10:02

	now = time.Date(2026, 3, 1, 10, 13, 0, 0, time.UTC)
	tr.cutBuckets(now)
	tr.closeSegment(now)

	var got [][2]string
	for _, e := range em.events {
		if e.typ == "uptime" {
			d := e.data.(protocol.UptimePayload)
			got = append(got, [2]string{d.Start.Format("15:04"), d.End.Format("15:04")})
		}
	}
	want := [][2]string{{"10:02", "10:05"}, {"10:05", "10:10"}, {"10:10", "10:13"}}
	if len(got) != len(want) {
		t.Fatalf("kutilgan %v, keldi %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kutilgan %v, keldi %v", want, got)
		}
	}
}

func TestUncleanShutdownDetectedOnNextBoot(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	boot1 := now.Add(-time.Minute)
	tr := newTracker(t, em, boot1, &now)
	tr.Start() // birinchi ishga tushish
	// ... kompyuter tok o'chib qolib o'chdi: stop() chaqirilmadi

	em2 := &fakeEmitter{}
	now = now.Add(5 * time.Hour)
	boot2 := now.Add(-time.Minute)
	tr2 := newTracker(t, em2, boot2, &now)
	tr2.StatePath = tr.StatePath
	tr2.Start()

	kinds := em2.kinds()
	if len(kinds) != 2 || kinds[0] != "unclean_shutdown" || kinds[1] != "boot" {
		t.Fatalf("kutilgan [unclean_shutdown boot], keldi %v", kinds)
	}
}

func TestCleanStopThenBoot(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	tr := newTracker(t, em, now.Add(-time.Minute), &now)
	tr.Start()
	tr.stop(true)

	em2 := &fakeEmitter{}
	now = now.Add(10 * time.Hour)
	tr2 := newTracker(t, em2, now.Add(-time.Minute), &now)
	tr2.StatePath = tr.StatePath
	tr2.Start()

	if k := em2.kinds(); len(k) != 1 || k[0] != "boot" {
		t.Fatalf("to'g'ri o'chirishdan keyin faqat boot kutilgan edi, keldi %v", k)
	}
}

func TestAgentRestartWithinSameBoot(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	boot := now.Add(-time.Hour)
	tr := newTracker(t, em, boot, &now)
	tr.Start()
	tr.stop(false)

	em2 := &fakeEmitter{}
	now = now.Add(time.Minute)
	tr2 := newTracker(t, em2, boot, &now)
	tr2.StatePath = tr.StatePath
	tr2.Start()
	if k := em2.kinds(); len(k) != 1 || k[0] != "agent_start" {
		t.Fatalf("kutilgan [agent_start], keldi %v", k)
	}
}

// --- Uyqu va Windows Fast Startup ---

// fakeWindows — Windows'ga o'xshash muhit: uyqu vaqti SleptTotal orqali beriladi,
// Fast Startup javobini test o'zi belgilaydi.
type fakeWindows struct {
	slept time.Duration
	fast  bool
	known bool
	asked []time.Time // FastStartupSince qaysi `since` bilan chaqirilgani

	shutdownAt time.Time // "Shut down" bosilgan payt (User32/1074 yozuvi); nol — bosilmagan
	notified   []string  // OnSuspend sabablari va "resume"
}

func newWindowsTracker(t *testing.T, em *fakeEmitter, now *time.Time, w *fakeWindows) *Tracker {
	tr := newTracker(t, em, now.Add(-time.Hour), now)
	tr.SleptTotal = func() time.Duration { return w.slept }
	tr.FastStartupSince = func(since time.Time) (bool, bool, error) {
		w.asked = append(w.asked, since)
		return w.fast, w.known, nil
	}
	tr.ShutdownRequested = func(from, to time.Time) (bool, error) {
		return !w.shutdownAt.IsZero() && !w.shutdownAt.Before(from) && !w.shutdownAt.After(to), nil
	}
	tr.OnSuspend = func(reason string) { w.notified = append(w.notified, reason) }
	tr.OnResume = func() { w.notified = append(w.notified, "resume") }
	return tr
}

func wantKinds(t *testing.T, em *fakeEmitter, want ...string) {
	t.Helper()
	if got := em.kinds(); !slices.Equal(got, want) {
		t.Fatalf("hodisalar: kutilgan %v, keldi %v", want, got)
	}
}

// "Shut down" (Fast Startup) bosildi, Suspend signali KELMADI — faqat soatlardan seziladi.
func TestFastStartupWithoutSignalBecomesShutdownAndBoot(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 15, 0, 0, 0, time.UTC)
	w := &fakeWindows{fast: true, known: true}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()

	now = now.Add(10 * time.Second) // 15:00:10
	tr.tick(now)

	// 15:00:15 da o'chirildi, ertasi kuni 07:30:00 da yoqildi
	off := time.Date(2026, 3, 1, 15, 0, 15, 0, time.UTC)
	on := time.Date(2026, 3, 2, 7, 30, 0, 0, time.UTC)
	w.slept += on.Sub(off)
	now = on
	tr.tick(now)

	if k := em.kinds(); len(k) != 3 || k[0] != "agent_start" || k[1] != "shutdown" || k[2] != "boot" {
		t.Fatalf("kutilgan [agent_start shutdown boot], keldi %v", k)
	}
	if got := em.powerTime("shutdown"); !got.Equal(off) {
		t.Fatalf("shutdown vaqti %v bo'lishi kerak edi, keldi %v", off, got)
	}
	if got := em.powerTime("boot"); !got.Equal(on) {
		t.Fatalf("boot vaqti %v bo'lishi kerak edi, keldi %v", on, got)
	}
	if len(w.asked) == 0 || !w.asked[0].Equal(off) {
		t.Fatalf("jurnal o'chirilgan paytdan boshlab so'ralishi kerak edi: %v", w.asked)
	}
	// Tun bo'yi "yoniq" bo'lak yozilmasligi kerak
	for _, e := range em.events {
		if e.typ == "uptime" && e.data.(protocol.UptimePayload).End.After(time.Date(2026, 3, 1, 15, 0, 15, 0, time.UTC)) {
			t.Fatalf("o'chiq vaqt uchun uptime yozildi: %v", e.data)
		}
	}
}

// Suspend/Resume signallari keldi va Windows "Fast Startup" deb tasdiqladi.
func TestFastStartupWithSignals(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 15, 0, 0, 0, time.UTC)
	w := &fakeWindows{fast: true, known: true}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()

	off := now.Add(3 * time.Second)
	tr.suspend(off)
	on := time.Date(2026, 3, 2, 7, 30, 0, 0, time.UTC)
	w.slept += on.Sub(off)
	tr.checkSlept(on, true) // Resume signali
	tr.tick(on.Add(10 * time.Second))

	if k := em.kinds(); len(k) != 3 || k[1] != "shutdown" || k[2] != "boot" {
		t.Fatalf("kutilgan [agent_start shutdown boot], keldi %v", k)
	}
	if got := em.powerTime("shutdown"); !got.Equal(off) {
		t.Fatalf("shutdown vaqti signal vaqti (%v) bo'lishi kerak edi, keldi %v", off, got)
	}
}

// Oddiy uyqu: Windows yuklanish yozuvi chiqmaydi -> 2 daqiqadan keyin "sleep + wake".
func TestPlainSleepResolvedAfterWait(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w := &fakeWindows{known: false}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()

	off := now.Add(5 * time.Second)
	w.slept += 40 * time.Minute
	now = off.Add(40 * time.Minute)
	tr.tick(now)
	if k := em.kinds(); len(k) != 1 {
		t.Fatalf("javob kelguncha sleep/wake yozilmasligi kerak, keldi %v", k)
	}

	for i := 0; i < 13; i++ { // 130 soniya
		now = now.Add(tickInterval)
		tr.tick(now)
	}
	if k := em.kinds(); len(k) != 3 || k[1] != "sleep" || k[2] != "wake" {
		t.Fatalf("kutilgan [agent_start sleep wake], keldi %v", k)
	}
	if got := em.powerTime("sleep"); !got.Equal(off) {
		t.Fatalf("sleep vaqti %v bo'lishi kerak edi, keldi %v", off, got)
	}
	// Kutish paytida ham kompyuter yoniq deb hisoblanadi: 12:45 chegarasidan o'tgach
	// birinchi bo'lak aynan uyg'ongan paytdan (12:40:05) boshlanishi kerak
	woke := off.Add(40 * time.Minute)
	for i := 0; i < 30; i++ {
		now = now.Add(tickInterval)
		tr.tick(now)
	}
	if first := em.firstUptimeAfter(off); !first.Equal(woke) {
		t.Fatalf("uyg'ongandan keyingi bo'lak %v da boshlanishi kerak edi, keldi %v", woke, first)
	}
}

// Qisqa to'xtalish (masalan og'ir yuklama) uyqu deb hisoblanmaydi.
func TestShortPauseIsNotSleep(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w := &fakeWindows{}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()
	w.slept += 5 * time.Second
	now = now.Add(20 * time.Second)
	tr.tick(now)
	if k := em.kinds(); len(k) != 1 {
		t.Fatalf("faqat agent_start kutilgan edi, keldi %v", k)
	}
}

// Uxlab turganda tok o'chdi -> keyingi yoqilishda "sleep" (unclean_shutdown emas) + "boot".
func TestPowerLostWhileSleeping(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	tr := newWindowsTracker(t, em, &now, &fakeWindows{})
	tr.Start()
	off := now.Add(time.Minute)
	tr.suspend(off)
	// ... tok o'chdi, agent to'xtamadi

	em2 := &fakeEmitter{}
	now = now.Add(20 * time.Hour)
	tr2 := newTracker(t, em2, now.Add(-time.Minute), &now)
	tr2.StatePath = tr.StatePath
	tr2.Start()

	if k := em2.kinds(); len(k) != 2 || k[0] != "sleep" || k[1] != "boot" {
		t.Fatalf("kutilgan [sleep boot], keldi %v", k)
	}
	if got := em2.powerTime("sleep"); !got.Equal(off) {
		t.Fatalf("sleep vaqti %v bo'lishi kerak edi, keldi %v", off, got)
	}
}

func (f *fakeEmitter) powerTime(kind string) time.Time {
	for _, e := range f.events {
		if e.typ == "power" && e.data.(protocol.PowerPayload).Kind == kind {
			return e.ts
		}
	}
	return time.Time{}
}

func (f *fakeEmitter) firstUptimeAfter(t time.Time) time.Time {
	for _, e := range f.events {
		if e.typ == "uptime" && e.ts.After(t) {
			return e.ts
		}
	}
	return time.Time{}
}

// "Shut down" (Fast Startup): server va jurnal buni kompyuter YOQILISHINI KUTMASDAN bilishi kerak.
// Signal bilan muzlash orasida navbatdagi 10 soniyalik tekshiruv ham ishlab qoladi.
func TestFastStartupShutdownReportedImmediately(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 15, 0, 0, 0, time.UTC)
	w := &fakeWindows{known: false}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()

	off := now.Add(3 * time.Second)
	w.shutdownAt = off.Add(-100 * time.Millisecond)
	tr.suspendSignal(off)
	wantKinds(t, em, "agent_start", "shutdown")
	if got := em.powerTime("shutdown"); !got.Equal(off) {
		t.Fatalf("shutdown vaqti %v bo'lishi kerak edi, keldi %v", off, got)
	}
	if !slices.Equal(w.notified, []string{protocol.CloseReasonShutdown}) {
		t.Fatalf("server xabari: %v", w.notified)
	}

	now = off.Add(4 * time.Second)
	tr.tick(now) // hali muzlamagan — bu uyg'onish emas
	if !tr.sleeping || len(w.notified) != 1 {
		t.Fatalf("muzlashgacha bo'lgan tekshiruv uyg'onish deb qabul qilindi: sleeping=%v, %v", tr.sleeping, w.notified)
	}

	on := time.Date(2026, 3, 2, 7, 30, 0, 0, time.UTC)
	w.slept += on.Sub(off.Add(8 * time.Second))
	now = on
	tr.checkSlept(on, true)
	for range 15 { // yozuv kech chiqsa ham ikkinchi marta yozilmaydi
		now = now.Add(tickInterval)
		tr.tick(now)
	}
	wantKinds(t, em, "agent_start", "shutdown", "boot")
	if got := em.powerTime("boot"); !got.Equal(on) {
		t.Fatalf("boot vaqti %v bo'lishi kerak edi, keldi %v", on, got)
	}
	if !slices.Equal(w.notified, []string{protocol.CloseReasonShutdown, "resume"}) {
		t.Fatalf("server xabarlari: %v", w.notified)
	}
	for _, e := range em.events { // tun bo'yi "yoniq" bo'lak yozilmasin
		if e.typ == "uptime" {
			if d := e.data.(protocol.UptimePayload); d.End.After(off) && d.Start.Before(on) {
				t.Fatalf("o'chiq vaqt uchun uptime yozildi: %v", d)
			}
		}
	}
}

// Oddiy uyqu (qopqoq yopildi): serverga "sleep" deyiladi, muzlashgacha bo'lgan tekshiruv
// soxta "uyg'ondi" yozmaydi.
func TestSleepSignalWithTickBeforeFreeze(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w := &fakeWindows{known: false}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()

	off := now.Add(3 * time.Second)
	w.shutdownAt = off.Add(-time.Hour) // bir soat oldingi (bajarilmagan) o'chirish — aloqasi yo'q
	tr.suspendSignal(off)
	now = off.Add(4 * time.Second)
	tr.tick(now)

	on := off.Add(40 * time.Minute)
	w.slept += on.Sub(now.Add(time.Second))
	now = on
	tr.checkSlept(on, true)
	for range 13 {
		now = now.Add(tickInterval)
		tr.tick(now)
	}
	wantKinds(t, em, "agent_start", "sleep", "wake")
	if s, k := em.powerTime("sleep"), em.powerTime("wake"); !s.Equal(off) || !k.Equal(on) {
		t.Fatalf("uyqu %v – %v bo'lishi kerak edi, keldi %v – %v", off, on, s, k)
	}
	if !slices.Equal(w.notified, []string{protocol.CloseReasonSleep, "resume"}) {
		t.Fatalf("server xabarlari: %v", w.notified)
	}
}

// Suspend signali keldi, lekin kompyuter uxlamadi: aloqa tiklanadi, "yoniq" vaqt uzilmaydi.
func TestSuspendThatNeverHappens(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w := &fakeWindows{}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()
	now = now.Add(2 * time.Second)
	tr.suspendSignal(now)
	for range 31 {
		now = now.Add(tickInterval)
		tr.tick(now)
	}
	wantKinds(t, em, "agent_start")
	if !slices.Equal(w.notified, []string{protocol.CloseReasonSleep, "resume"}) {
		t.Fatalf("server xabarlari: %v", w.notified)
	}
	var total time.Duration
	for _, e := range em.events {
		if e.typ == "uptime" {
			d := e.data.(protocol.UptimePayload)
			total += d.End.Sub(d.Start)
		}
	}
	if total != 5*time.Minute { // 12:00:00 – 12:05:00, uzilishsiz
		t.Fatalf("yoniq vaqt %v, kutilgan 5m", total)
	}
}

// Signal navbatda turganda kompyuter uxlab uyg'ongan: serverga kechikkan "uxlayapman" aytilmaydi.
func TestSuspendSignalHandledAfterWake(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w := &fakeWindows{fast: true, known: true}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()
	off := now.Add(5 * time.Second)
	w.slept += time.Hour
	now = off.Add(time.Hour)
	tr.suspendSignal(now)
	tr.checkSlept(now.Add(time.Millisecond), true)
	wantKinds(t, em, "agent_start", "shutdown", "boot")
	if got := em.powerTime("shutdown"); !got.Equal(off) {
		t.Fatalf("shutdown vaqti %v bo'lishi kerak edi, keldi %v", off, got)
	}
	if slices.Contains(w.notified, protocol.CloseReasonSleep) || slices.Contains(w.notified, protocol.CloseReasonShutdown) {
		t.Fatalf("kechikkan xabar yuborildi: %v", w.notified)
	}
}

// Fast Startup bilan o'chirilgan, keyingi yoqilish esa to'liq (tok uzilgan, gibernatsiya fayli
// yaroqsiz): "shutdown" ikki marta yozilmaydi va soxta "sleep" chiqmaydi.
func TestFastStartupThenColdBoot(t *testing.T) {
	for _, reported := range []bool{true, false} {
		em := &fakeEmitter{}
		now := time.Date(2026, 3, 1, 18, 0, 0, 0, time.UTC)
		w := &fakeWindows{}
		tr := newWindowsTracker(t, em, &now, w)
		tr.Start()
		off := now.Add(time.Minute)
		if reported {
			w.shutdownAt = off
		}
		tr.suspendSignal(off)
		w.shutdownAt = off // reported=false: yozuv jurnalga kech tushdi, o'chish paytida ko'rinmadi

		now = now.Add(14 * time.Hour)
		tr2 := newWindowsTracker(t, em, &now, w)
		tr2.BootTime = func() (time.Time, error) { return now.Add(-time.Minute), nil }
		tr2.StatePath = tr.StatePath
		tr2.Start()
		wantKinds(t, em, "agent_start", "shutdown", "boot")
		if got := em.powerTime("shutdown"); !got.Equal(off) {
			t.Fatalf("reported=%v: shutdown vaqti %v bo'lishi kerak edi, keldi %v", reported, off, got)
		}
	}
}

// Gibernatsiya o'rniga Windows xizmatni to'liq to'xtatdi: bitta "shutdown", takrorsiz.
func TestStopAfterSuspendSignal(t *testing.T) {
	em := &fakeEmitter{}
	now := time.Date(2026, 3, 1, 18, 0, 0, 0, time.UTC)
	w := &fakeWindows{shutdownAt: now}
	tr := newWindowsTracker(t, em, &now, w)
	tr.Start()
	now = now.Add(time.Second)
	tr.suspendSignal(now)
	now = now.Add(5 * time.Second)
	tr.stop(true)
	wantKinds(t, em, "agent_start", "shutdown")
	if st := tr.load(); !st.CleanStop || st.ShutdownWritten || !st.SleepingSince.IsZero() {
		t.Fatalf("diskdagi holat: %+v", st)
	}
}
