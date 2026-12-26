// Package usage — foydalanuvchi qaysi dasturda qancha vaqt ishlaganini kuzatish.
//
// Helper har soniyada aktiv (foreground) oynaning dasturini so'raydi va
// ketma-ket bir xil natijalarni bitta "sessiyaga" birlashtiradi.
// Foydalanuvchi uzoq vaqt hech narsa bosmasa (idle) — vaqt hisoblanmaydi.
//
// Maxfiylik: faqat dastur nomi va yo'li yig'iladi. Oyna sarlavhasi (masalan
// ochilgan sayt yoki hujjat nomi) YIG'ILMAYDI.
package usage

import "time"

// Session — bitta dasturda uzluksiz ishlangan vaqt.
type Session struct {
	App     string    `json:"app"`  // chrome.exe
	Path    string    `json:"path"` // C:\Program Files\Google\Chrome\Application\chrome.exe
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Seconds int       `json:"seconds"`
}

// Message — Helper -> Collector xabari (bitta JSON qator).
type Message struct {
	Type     string    `json:"type"` // hello | usage | icon | bye
	PID      int       `json:"pid,omitempty"`
	Sessions []Session `json:"sessions,omitempty"`
	Icon     *Icon     `json:"icon,omitempty"`
}

// Icon — Helper foydalanuvchi huquqida ajratgan dastur ikonkasi. Foydalanuvchi profilidagi dasturlar
// (Telegram, o'yinlar) fayliga Collector xizmati kira olmaydi — ikonkani faqat Helper o'qiy oladi.
type Icon struct {
	Key    string `json:"key"` // protocol.ExeIconKey: "exe:telegram.exe"
	SHA256 string `json:"sha256"`
	PNG    []byte `json:"png"`
}

const (
	IdleLimit  = 5 * time.Minute // shuncha vaqt klaviatura/sichqoncha ishlatilmasa — idle
	maxGap     = 5 * time.Second // namunalar orasidagi ruxsat etilgan uzilish
	minSession = time.Second
)

type Aggregator struct {
	cur  *Session
	done []Session
}

// Observe — bitta namuna (odatda har soniyada).
func (a *Aggregator) Observe(now time.Time, app, path string, idle time.Duration) {
	if app == "" || idle >= IdleLimit {
		a.closeCurrent()
		return
	}
	if a.cur != nil && a.cur.App == app && a.cur.Path == path && now.Sub(a.cur.End) <= maxGap {
		a.cur.End = now
		return
	}
	a.closeCurrent()
	a.cur = &Session{App: app, Path: path, Start: now, End: now}
}

// Flush — tugagan sessiyalarni qaytaradi. Davom etayotgan sessiya `now` da
// kesiladi va shu nuqtadan davom etadi (uzun sessiya ham vaqtida yetib boradi).
func (a *Aggregator) Flush(now time.Time) []Session {
	if a.cur != nil {
		cont := Session{App: a.cur.App, Path: a.cur.Path, Start: a.cur.End, End: a.cur.End}
		a.closeCurrent()
		a.cur = &cont
	}
	out := a.done
	a.done = nil
	return out
}

func (a *Aggregator) closeCurrent() {
	if a.cur == nil {
		return
	}
	if d := a.cur.End.Sub(a.cur.Start); d >= minSession {
		a.cur.Seconds = int(d.Round(time.Second) / time.Second)
		a.done = append(a.done, *a.cur)
	}
	a.cur = nil
}
