//go:build !windows

package platform

import "time"

// Linux va macOS'da Go'ning monoton soati uyquda to'xtaydi, shuning uchun power tracker
// uyquni "devor soati - monoton soat" farqidan o'zi aniqlaydi. Windows'dagi Fast Startup
// muammosi bu tizimlarda yo'q. Shu sababli hamma yordamchilar bo'sh (nil) qoldiriladi.
var (
	SleptTotal        func() time.Duration
	FastStartupSince  func(since time.Time) (fast, known bool, err error)
	ShutdownRequested func(from, to time.Time) (bool, error)
)

// SessionLoggedOn — Windows seanslari uchun; bu tizimlarda Helper SIGTERM olib, o'zi xayrlashadi.
func SessionLoggedOn(uint32) (bool, error) { return false, nil }
