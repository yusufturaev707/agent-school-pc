// Package icons — dastur ikonkasini (exe/dll/ico ichidagi resurs) PNG ko'rinishida ajratib oladi.
//
// Admin panel dasturlarni "o'z" ikonkasi bilan ko'rsatadi: Chrome — Chrome ikonkasi, o'yin — o'yin
// ikonkasi. Ikonka kompyuterning o'zidan olinadi (internetdan emas), shuning uchun maktablardagi
// mahalliy dasturlar ham to'g'ri ko'rinadi.
package icons

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
)

// ErrUnsupported — bu OS'da ikonka ajratilmaydi (Linux/macOS: panel brend belgisini ishlatadi).
var ErrUnsupported = errors.New("icons: bu OS'da qo'llab-quvvatlanmaydi")

// ErrEmpty — faylda ikonka yo'q yoki u butunlay shaffof.
var ErrEmpty = errors.New("icons: ikonka topilmadi")

// Extract — src: "C:\...\app.exe", "C:\...\app.exe,-101" (registrdagi DisplayIcon ko'rinishi) yoki .ico.
// size — kvadrat o'lcham (px). Natija: PNG baytlari va ularning SHA-256 (hex).
func Extract(src string, size int) (pngData []byte, sum string, err error) {
	img, err := extract(src, size)
	if err != nil {
		return nil, "", err
	}
	if transparent(img) {
		return nil, "", ErrEmpty
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(h[:]), nil
}

func transparent(img *image.NRGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return false
		}
	}
	return true
}
