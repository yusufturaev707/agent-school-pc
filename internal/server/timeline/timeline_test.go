package timeline

import (
	"reflect"
	"testing"
	"time"
)

func at(h, m int) time.Time { return time.Date(2026, 3, 1, h, m, 0, 0, time.UTC) }

func TestMergeAdjacentUptimeBuckets(t *testing.T) {
	// Agent 5 daqiqalik bo'laklar yuboradi — ular bitta oraliqqa birlashishi kerak
	var buckets []Interval
	for m := 0; m < 30; m += 5 {
		buckets = append(buckets, Interval{at(8, m), at(8, m).Add(5 * time.Minute)})
	}
	got := Merge(buckets, MergeGap)
	if want := []Interval{{at(8, 0), at(8, 30)}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Merge = %v", got)
	}
}

func TestOnlineIntervalsWithInitialState(t *testing.T) {
	events := []StatusEvent{{at(10, 0), "no_connection"}, {at(11, 0), "online"}}
	got := OnlineIntervals(events, "online", at(9, 0), at(12, 0))
	want := []Interval{{at(9, 0), at(10, 0)}, {at(11, 0), at(12, 0)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OnlineIntervals = %v", got)
	}
}

func TestTimelineDistinguishesOffAndNoConnection(t *testing.T) {
	// 8:00-12:00 yoniq; 10:00-11:00 da internet yo'q edi; qolgan vaqt o'chiq.
	uptime := []Interval{{at(8, 0), at(12, 0)}}
	online := []Interval{{at(8, 0), at(10, 0)}, {at(11, 0), at(12, 0)}}

	segments := Build(uptime, online, at(6, 0), at(14, 0))
	type row struct {
		from, to int
		state    string
	}
	var got []row
	for _, s := range segments {
		got = append(got, row{s.Start.Hour(), s.End.Hour(), s.State})
	}
	want := []row{{6, 8, "off"}, {8, 10, "on"}, {10, 11, "on_no_connection"}, {11, 12, "on"}, {12, 14, "off"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("segmentlar = %v", got)
	}
	totals := Summarize(segments)
	if totals["on"] != 3*3600 || totals["on_no_connection"] != 3600 || totals["off"] != 4*3600 {
		t.Fatalf("totals = %v", totals)
	}
}

func TestHeartbeatWithoutUptimeCountsAsOn(t *testing.T) {
	// Eng oxirgi 5 daqiqalik bo'lak hali kelmagan, lekin heartbeat bor
	segments := Build(nil, []Interval{{at(9, 0), at(9, 3)}}, at(9, 0), at(9, 3))
	if len(segments) != 1 || segments[0].State != "on" || segments[0].Seconds != 180 {
		t.Fatalf("segmentlar = %+v", segments)
	}
}

func TestEmptyRangeIsAllOff(t *testing.T) {
	segments := Build(nil, nil, at(9, 0), at(10, 0))
	if len(segments) != 1 || segments[0].State != StateOff {
		t.Fatalf("segmentlar = %+v", segments)
	}
}

// Aloqa 10:00 da kutilmaganda uzilgan va kompyuter hali qaytmagan: undan keyingi vaqt "o'chiq"
// emas, "noma'lum". Uzilishdan oldingi o'chiq vaqt esa o'zgarmaydi.
func TestMarkUnknownAfterLostConnection(t *testing.T) {
	segments := Build([]Interval{{at(8, 0), at(10, 0)}}, []Interval{{at(8, 0), at(10, 0)}}, at(6, 0), at(12, 0))
	got := MarkUnknown(segments, at(10, 0))
	if len(got) != 3 || got[0].State != StateOff || got[1].State != StateOn || got[2].State != StateUnknown {
		t.Fatalf("segmentlar = %+v", got)
	}
	if totals := Summarize(got); totals[StateOff] != 2*3600 || totals[StateUnknown] != 2*3600 {
		t.Fatalf("totals = %v", totals)
	}

	// Butun oraliq o'chiq, uzilish o'rtasida — bo'lak ikkiga bo'linadi
	got = MarkUnknown(Build(nil, nil, at(9, 0), at(12, 0)), at(10, 0))
	if len(got) != 2 || got[0].Seconds != 3600 || got[1].State != StateUnknown || got[1].Seconds != 2*3600 || !got[1].Start.Equal(at(10, 0)) {
		t.Fatalf("bo'lingan segmentlar = %+v", got)
	}

	// Oraliq uzilishdan oldin tugagan (o'tgan kun) — hech narsa o'zgarmaydi
	if got = MarkUnknown(Build(nil, nil, at(6, 0), at(9, 0)), at(10, 0)); len(got) != 1 || got[0].State != StateOff {
		t.Fatalf("eski oraliq = %+v", got)
	}
}
