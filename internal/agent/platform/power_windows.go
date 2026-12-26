package platform

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Bu fayl Windows'ning "Fast Startup" (tezkor ishga tushirish) rejimini aniqlash uchun.
//
// Muammo: Fast Startup yoqilgan bo'lsa (Windows 10/11'da sukut bo'yicha), "Shut down"
// kompyuterni to'liq o'chirmaydi — tizim qismi gibernatsiyaga ketadi. Keyingi yoqilishda
// xizmatlar qayta ishga tushmaydi, avvalgi holatidan davom etadi. Natijada:
//   - GetTickCount64 nollanmaydi -> BootTime() eski (oxirgi TO'LIQ yoqilish) vaqtni beradi;
//   - Go'ning monoton soati Windows'da uyquda ham yuradi -> "devor soati - monoton soat"
//     usuli uyquni sezmaydi.
// Shuning uchun power tracker'ga yordamchilar beriladi: SleptTotal, FastStartupSince (yoqilgandan
// keyin aniqlash) va ShutdownRequested (o'chish PAYTIDA aniqlash).

var (
	procQueryUnbiasedInterruptTime = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryUnbiasedInterruptTime")

	wevtapi       = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery  = wevtapi.NewProc("EvtQuery")
	procEvtNext   = wevtapi.NewProc("EvtNext")
	procEvtRender = wevtapi.NewProc("EvtRender")
	procEvtClose  = wevtapi.NewProc("EvtClose")
)

// SleptTotal — kompyuter yoqilganidan beri uyqu va gibernatsiyada o'tgan umumiy vaqt.
//
// GetTickCount64 uyqudagi vaqtni ham hisoblaydi, QueryUnbiasedInterruptTime esa
// hisoblamaydi. Ikkalasining farqi — aynan uxlab o'tgan vaqt.
func SleptTotal() time.Duration {
	var unbiased uint64 // 100 nanosekund birligida
	if r, _, _ := procQueryUnbiasedInterruptTime.Call(uintptr(unsafe.Pointer(&unbiased))); r == 0 {
		return 0
	}
	ms, _, _ := procGetTickCount64.Call()
	slept := time.Duration(ms)*time.Millisecond - time.Duration(unbiased)*100
	if slept < 0 { // ikki soat bir lahzada o'qilmaydi — millisekundlik farq bo'lishi mumkin
		return 0
	}
	return slept
}

// Windows yuklanish turlari (System jurnali, Microsoft-Windows-Kernel-Boot, Event ID 27).
const (
	bootTypeCold        = 0 // oddiy, to'liq yoqilish
	bootTypeFastStartup = 1 // Fast Startup: "Shut down"dan keyingi yoqilish
	bootTypeHibernate   = 2 // foydalanuvchi tanlagan "Hibernate"dan uyg'onish
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryReverseDirection = 0x200 // eng yangisi birinchi
	evtRenderEventXML        = 1
)

// FastStartupSince — `since` vaqtidan keyin kompyuter Fast Startup orqali yoqilganmi.
//
//	known=false — Windows hali yuklanish yozuvini qoldirmagan (yoki umuman qoldirmaydi:
//	              oddiy uyqudan uyg'onishda bu yozuv bo'lmaydi). Biroz keyin qayta so'rash mumkin.
//	known=true  — yozuv topildi, fast uning natijasi.
//
// Collector xizmati (NT SERVICE\SchoolAgent) System jurnalini o'qiy oladi:
// jurnal ruxsatlarida "SU" (service sifatida ishlovchi akkauntlar) o'qish huquqiga ega.
func FastStartupSince(since time.Time) (fast, known bool, err error) {
	bootType, ok, err := bootTypeSince(since)
	if err != nil || !ok {
		return false, false, err
	}
	return bootType == bootTypeFastStartup, true, nil
}

// bootTypeSince — `since`dan keyingi eng oxirgi Kernel-Boot/27 yozuvidagi BootType.
func bootTypeSince(since time.Time) (bootType int, ok bool, err error) {
	text, ok, err := latestSystemEvent(fmt.Sprintf(
		"*[System[Provider[@Name='Microsoft-Windows-Kernel-Boot'] and EventID=27 and TimeCreated[@SystemTime>='%s']]]",
		eventTime(since)))
	if err != nil || !ok {
		return 0, false, err
	}
	return parseBootType(text)
}

// System jurnalidagi User32 yozuvlari: o'chirish yoki qayta yuklash so'raldi / so'rov bekor qilindi.
const (
	eventShutdownRequested = 1074
	eventShutdownAborted   = 1075
)

// ShutdownRequested — [from, to] oralig'ida kompyuterni o'chirish so'ralganmi (Boshlash menyusi,
// quvvat tugmasi, `shutdown` buyrug'i). Bekor qilingan bo'lsa — false.
//
// "Shut down" bosilganda Windows User32/1074 yozuvini tizim to'xtashidan OLDIN qoldiradi —
// Fast Startup'da ham. Oddiy uyquda (qopqoq yopildi, "Sleep") bunday yozuv bo'lmaydi. Demak,
// Suspend signali kelganda bu yozuv bor bo'lsa — kompyuter uxlamayapti, o'chyapti.
func ShutdownRequested(from, to time.Time) (bool, error) {
	text, ok, err := latestSystemEvent(fmt.Sprintf(
		"*[System[Provider[@Name='User32'] and (EventID=%d or EventID=%d) and TimeCreated[@SystemTime>='%s' and @SystemTime<='%s']]]",
		eventShutdownRequested, eventShutdownAborted, eventTime(from), eventTime(to)))
	if err != nil || !ok {
		return false, err
	}
	id, err := parseEventID(text)
	return id == eventShutdownRequested, err
}

func eventTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// latestSystemEvent — System jurnalidan so'rovga mos eng yangi yozuv (XML). ok=false — yozuv yo'q.
func latestSystemEvent(query string) (text string, ok bool, err error) {
	channel, _ := windows.UTF16PtrFromString("System")
	q, err := windows.UTF16PtrFromString(query)
	if err != nil {
		return "", false, err
	}
	results, _, callErr := procEvtQuery.Call(0, uintptr(unsafe.Pointer(channel)), uintptr(unsafe.Pointer(q)),
		evtQueryChannelPath|evtQueryReverseDirection)
	if results == 0 {
		return "", false, fmt.Errorf("EvtQuery: %w", callErr)
	}
	defer procEvtClose.Call(results)

	var event uintptr
	var returned uint32
	const timeoutMs = 2000
	r, _, callErr := procEvtNext.Call(results, 1, uintptr(unsafe.Pointer(&event)), timeoutMs, 0,
		uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		if errors.Is(callErr, windows.ERROR_NO_MORE_ITEMS) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("EvtNext: %w", callErr)
	}
	defer procEvtClose.Call(event)

	text, err = renderEventXML(event)
	return text, err == nil, err
}

// renderEventXML — hodisani XML matn ko'rinishida qaytaradi.
func renderEventXML(event uintptr) (string, error) {
	var used, props uint32
	// 1-chaqiruv: kerakli bufer hajmini (baytlarda) bilib olamiz
	procEvtRender.Call(0, event, evtRenderEventXML, 0, 0,
		uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
	if used == 0 {
		return "", errors.New("EvtRender: bo'sh javob")
	}
	buf := make([]uint16, used/2+1)
	r, _, callErr := procEvtRender.Call(0, event, evtRenderEventXML, uintptr(len(buf)*2),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
	if r == 0 {
		return "", fmt.Errorf("EvtRender: %w", callErr)
	}
	return windows.UTF16ToString(buf), nil
}

// parseEventID — <System><EventID Qualifiers='32768'>1074</EventID>... dan raqamni oladi.
func parseEventID(text string) (int, error) {
	var doc struct {
		ID int `xml:"System>EventID"`
	}
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		return 0, fmt.Errorf("hodisa XML'i: %w", err)
	}
	return doc.ID, nil
}

// parseBootType — <EventData><Data Name='BootType'>1</Data>... dan raqamni oladi.
func parseBootType(text string) (int, bool, error) {
	var doc struct {
		Data []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
		} `xml:"EventData>Data"`
	}
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		return 0, false, fmt.Errorf("hodisa XML'i: %w", err)
	}
	for _, d := range doc.Data {
		if d.Name == "BootType" {
			n, err := strconv.Atoi(d.Value)
			if err != nil {
				return 0, false, fmt.Errorf("BootType=%q: %w", d.Value, err)
			}
			return n, true, nil
		}
	}
	return 0, false, errors.New("hodisada BootType maydoni yo'q")
}
