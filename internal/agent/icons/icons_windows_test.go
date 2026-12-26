package icons

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Haqiqiy Windows fayllaridan ikonka ajratish: notepad (32-bit alfa), explorer, va noto'g'ri yo'l.
func TestExtractSystemIcons(t *testing.T) {
	win := os.Getenv("SystemRoot")
	for _, src := range []string{
		filepath.Join(win, "notepad.exe"),
		filepath.Join(win, "explorer.exe") + ",0",
		`%SystemRoot%\System32\shell32.dll,-16769`, // resurs ID bilan (manfiy) va muhit o'zgaruvchisi
	} {
		data, sum, err := Extract(src, 48)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: PNG emas: %v", src, err)
		}
		if b := img.Bounds(); b.Dx() != 48 || b.Dy() != 48 {
			t.Errorf("%s: o'lcham %v", src, b)
		}
		if len(sum) != 64 || len(data) > 64*1024 {
			t.Errorf("%s: sha=%q hajm=%d", src, sum, len(data))
		}
	}
	if _, _, err := Extract(`C:\yoq\fayl.exe`, 48); err == nil {
		t.Error("mavjud bo'lmagan fayl xato bermadi")
	}
}
