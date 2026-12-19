package power

import (
	"io"
	"log/slog"
	"path/filepath"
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
}

func newWindowsTracker(t *testing.T, em *fakeEmitter, now *time.Time, w *fakeWindows) *Tracker {
	tr := newTracker(t, em, now.Add(-time.Hour), now)
	tr.SleptTotal = func() time.Duration { return w.slept }
	tr.FastStartupSince = func(since time.Time) (bool, bool, error) {
		w.asked = append(w.asked, since)
		return w.fast, w.known, nil
	}
	return tr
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
	tr.checkSlept(on) // Resume signali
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
