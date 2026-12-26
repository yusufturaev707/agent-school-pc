// Package timeline — kompyuter timeline'ini hisoblash (sof funksiyalar: DB'ga bog'liq emas).
//
// Kirish ma'lumotlari:
//  1. uptime bo'laklari — agent "kompyuter yoniq edi" deb yuborgan [start, end) oraliqlar.
//     Ular internet yo'q paytda ham buferga yoziladi, shuning uchun ishonchli.
//  2. status hodisalari — server ko'rgan aloqa holati: online / offline / no_connection.
//
// Natija — ketma-ket segmentlar:
//
//	on               — yoniq va aloqa bor
//	on_no_connection — yoniq, lekin aloqa yo'q edi (keyin bufer orqali bildik)
//	off              — o'chiq (yoki uyquda)
//	unknown          — aloqa uzilgan va kompyuter hali qaytmagan: yoniqmi yoki o'chiqmi, bilmaymiz
package timeline

import (
	"cmp"
	"slices"
	"time"
)

// MergeGap — ikki uptime bo'lagi orasidagi shu qadar uzilish "bitta oraliq" deb hisoblanadi.
const MergeGap = 90 * time.Second

const (
	StateOn             = "on"
	StateOnNoConnection = "on_no_connection"
	StateOff            = "off"
	StateUnknown        = "unknown"
)

type Interval struct {
	Start, End time.Time
}

type Segment struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	State   string    `json:"state"`
	Seconds int64     `json:"seconds"`
}

// StatusEvent — status_events jadvalidan bitta yozuv.
type StatusEvent struct {
	Time   time.Time
	Status string
}

// Merge — ustma-ust tushgan yoki bir-biridan `gap` dan yaqin oraliqlarni birlashtiradi.
func Merge(intervals []Interval, gap time.Duration) []Interval {
	sorted := slices.Clone(intervals)
	slices.SortStableFunc(sorted, func(a, b Interval) int { return a.Start.Compare(b.Start) })
	var merged []Interval
	for _, iv := range sorted {
		if n := len(merged); n > 0 && iv.Start.Sub(merged[n-1].End) <= gap {
			if iv.End.After(merged[n-1].End) {
				merged[n-1].End = iv.End
			}
			continue
		}
		merged = append(merged, iv)
	}
	return merged
}

// OnlineIntervals — status hodisalaridan "aloqa bor edi" oraliqlarini quradi.
// initial — rangeStart'dan oldingi oxirgi holat (bo'lmasa bo'sh qator).
func OnlineIntervals(events []StatusEvent, initial string, rangeStart, rangeEnd time.Time) []Interval {
	sorted := slices.Clone(events)
	slices.SortStableFunc(sorted, func(a, b StatusEvent) int {
		if c := a.Time.Compare(b.Time); c != 0 {
			return c
		}
		return cmp.Compare(a.Status, b.Status)
	})

	var result []Interval
	var onlineSince *time.Time
	if initial == "online" {
		t := rangeStart
		onlineSince = &t
	}
	for _, e := range sorted {
		ts := clamp(e.Time, rangeStart, rangeEnd)
		switch {
		case e.Status == "online" && onlineSince == nil:
			onlineSince = &ts
		case e.Status != "online" && onlineSince != nil:
			if ts.After(*onlineSince) {
				result = append(result, Interval{*onlineSince, ts})
			}
			onlineSince = nil
		}
	}
	if onlineSince != nil && rangeEnd.After(*onlineSince) {
		result = append(result, Interval{*onlineSince, rangeEnd})
	}
	return result
}

// Build — uptime va aloqa oraliqlaridan segmentlar ro'yxatini quradi.
func Build(uptime, online []Interval, rangeStart, rangeEnd time.Time) []Segment {
	var clipped []Interval
	for _, iv := range uptime {
		if iv.Start.Before(rangeEnd) && iv.End.After(rangeStart) {
			clipped = append(clipped, Interval{maxTime(iv.Start, rangeStart), minTime(iv.End, rangeEnd)})
		}
	}
	on := Merge(clipped, MergeGap)
	connected := Merge(online, 0)

	// Barcha chegaralarni yig'ib, har bir elementar bo'lak holatini aniqlaymiz.
	points := []time.Time{rangeStart, rangeEnd}
	for _, iv := range append(slices.Clone(on), connected...) {
		points = append(points, iv.Start, iv.End)
	}
	slices.SortFunc(points, func(a, b time.Time) int { return a.Compare(b) })
	points = slices.CompactFunc(points, func(a, b time.Time) bool { return a.Equal(b) })

	var bounds []time.Time
	for _, p := range points {
		if !p.Before(rangeStart) && !p.After(rangeEnd) {
			bounds = append(bounds, p)
		}
	}

	var segments []Segment
	for i := 0; i+1 < len(bounds); i++ {
		a, b := bounds[i], bounds[i+1]
		if !a.Before(b) {
			continue
		}
		state := StateOff
		switch {
		case contains(connected, a, b):
			// Heartbeat bor — demak yoniq (oxirgi 5 daqiqalik uptime bo'lagi hali kelmagan bo'lishi mumkin)
			state = StateOn
		case contains(on, a, b):
			state = StateOnNoConnection
		}
		if n := len(segments); n > 0 && segments[n-1].State == state && segments[n-1].End.Equal(a) {
			segments[n-1].End = b
			segments[n-1].Seconds = seconds(segments[n-1].Start, b)
			continue
		}
		segments = append(segments, Segment{Start: a, End: b, State: state, Seconds: seconds(a, b)})
	}
	return segments
}

// MarkUnknown — `since`dan keyingi "o'chiq" bo'laklarni "noma'lum" deb belgilaydi.
//
// Build uptime va aloqa bo'lmagan vaqtni "o'chiq" deb hisoblaydi. Bu agent qayta ulanib, buferini
// yuborgandan keyin to'g'ri. Lekin aloqa kutilmaganda uzilib, kompyuter hali qaytmagan bo'lsa,
// uning yoniq turgani ham mumkin (faqat internet yo'q) — "o'chiq" deyishga asos yo'q.
func MarkUnknown(segments []Segment, since time.Time) []Segment {
	out := make([]Segment, 0, len(segments)+1)
	for _, s := range segments {
		if s.State != StateOff || !s.End.After(since) {
			out = append(out, s)
			continue
		}
		if s.Start.Before(since) {
			out = append(out, Segment{Start: s.Start, End: since, State: StateOff, Seconds: seconds(s.Start, since)})
			s.Start = since
		}
		out = append(out, Segment{Start: s.Start, End: s.End, State: StateUnknown, Seconds: seconds(s.Start, s.End)})
	}
	return out
}

// Summarize — har holat bo'yicha jami soniyalar.
func Summarize(segments []Segment) map[string]int64 {
	totals := map[string]int64{StateOn: 0, StateOnNoConnection: 0, StateOff: 0, StateUnknown: 0}
	for _, s := range segments {
		totals[s.State] += s.Seconds
	}
	return totals
}

// contains — [start, end) bo'lak intervallardan biri ichidami? (intervallar birlashtirilgan bo'lishi shart)
func contains(intervals []Interval, start, end time.Time) bool {
	for _, iv := range intervals {
		if !iv.Start.After(start) && !end.After(iv.End) {
			return true
		}
	}
	return false
}

func seconds(a, b time.Time) int64 { return int64(b.Sub(a) / time.Second) }

func clamp(t, lo, hi time.Time) time.Time { return minTime(maxTime(t, lo), hi) }

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
