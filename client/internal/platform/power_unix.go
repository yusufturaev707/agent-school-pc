//go:build !windows

package platform

import "time"

// Linux va macOS'da Go'ning monoton soati uyquda to'xtaydi, shuning uchun power tracker
// uyquni "devor soati - monoton soat" farqidan o'zi aniqlaydi. Windows'dagi Fast Startup
// muammosi bu tizimlarda yo'q. Shu sababli ikkala yordamchi ham bo'sh (nil) qoldiriladi.
var (
	SleptTotal       func() time.Duration
	FastStartupSince func(since time.Time) (fast, known bool, err error)
)
