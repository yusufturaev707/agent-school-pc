package icons

import (
	"errors"
	"fmt"
	"image"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procPrivateExtractIconsW = user32.NewProc("PrivateExtractIconsW")
	procGetIconInfo          = user32.NewProc("GetIconInfo")
	procDestroyIcon          = user32.NewProc("DestroyIcon")
	procGetDIBits            = gdi32.NewProc("GetDIBits")
	procGetObjectW           = gdi32.NewProc("GetObjectW")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

type bitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// bitmapInfo — BITMAPINFO (32-bit uchun palitra kerak emas, lekin joy qoldiramiz).
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [4]uint32
}

func extract(src string, size int) (*image.NRGBA, error) {
	path, index := protocol.SplitIconSrc(src)
	if path == "" {
		return nil, ErrEmpty
	}
	if expanded, err := registry.ExpandString(path); err == nil {
		path = expanded
	}
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	hicon, err := loadIcon(path, index, size)
	if err != nil && index != 0 {
		hicon, err = loadIcon(path, 0, size) // indeks noto'g'ri bo'lsa — birinchi ikonka
	}
	if err != nil {
		return nil, err
	}
	defer procDestroyIcon.Call(uintptr(hicon))
	return iconToImage(hicon)
}

// loadIcon — PrivateExtractIconsW: kerakli o'lchamdagi eng yaxshi tasvirni oladi (kerak bo'lsa masshtablaydi).
// Manfiy indeks — resurs identifikatori (DisplayIcon'da "app.exe,-101" ko'rinishi).
func loadIcon(path string, index, size int) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var hicon windows.Handle
	var id uint32
	n, _, _ := procPrivateExtractIconsW.Call(uintptr(unsafe.Pointer(p)), uintptr(int32(index)),
		uintptr(size), uintptr(size), uintptr(unsafe.Pointer(&hicon)), uintptr(unsafe.Pointer(&id)), 1, 0)
	if n == 0 || n == 0xFFFFFFFF || hicon == 0 {
		return 0, ErrEmpty
	}
	return hicon, nil
}

func iconToImage(hicon windows.Handle) (*image.NRGBA, error) {
	var ii iconInfo
	if ok, _, err := procGetIconInfo.Call(uintptr(hicon), uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return nil, fmt.Errorf("GetIconInfo: %w", err)
	}
	defer procDeleteObject.Call(uintptr(ii.HbmMask))
	if ii.HbmColor == 0 {
		return nil, errors.New("icons: oq-qora ikonka") // juda eski format — brend belgisi yetarli
	}
	defer procDeleteObject.Call(uintptr(ii.HbmColor))

	var bm bitmap
	if n, _, _ := procGetObjectW.Call(uintptr(ii.HbmColor), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); n == 0 {
		return nil, errors.New("icons: GetObject")
	}
	w, h := int(bm.Width), int(bm.Height)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil, fmt.Errorf("icons: o'lcham %dx%d", w, h)
	}

	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil, errors.New("icons: CreateCompatibleDC")
	}
	defer procDeleteDC.Call(dc)

	color, err := dibits(dc, ii.HbmColor, w, h)
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasAlpha := false
	for i := 0; i < w*h; i++ {
		if color[i*4+3] != 0 {
			hasAlpha = true
			break
		}
	}
	var mask []byte
	if !hasAlpha { // eski 24-bit ikonka: shaffoflik AND-maskada
		if mask, err = dibits(dc, ii.HbmMask, w, h); err != nil {
			return nil, err
		}
	}
	for i := 0; i < w*h; i++ {
		b, g, r, a := color[i*4], color[i*4+1], color[i*4+2], color[i*4+3]
		if !hasAlpha {
			a = 255
			if mask[i*4] != 0 { // maskada oq — shaffof nuqta
				a = 0
			}
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
	return img, nil
}

// dibits — bitmap'ni 32-bit BGRA (yuqoridan pastga) ko'rinishida o'qiydi.
func dibits(dc uintptr, hbm windows.Handle, w, h int) ([]byte, error) {
	bi := bitmapInfo{Header: bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	buf := make([]byte, w*h*4)
	n, _, _ := procGetDIBits.Call(dc, uintptr(hbm), 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if int(n) != h {
		return nil, errors.New("icons: GetDIBits")
	}
	return buf, nil
}

// PathFromSrc — DisplayIcon qiymatidan fayl yo'li (muhit o'zgaruvchilari ochilgan). Test va loglar uchun.
func PathFromSrc(src string) string {
	path, _ := protocol.SplitIconSrc(src)
	if expanded, err := registry.ExpandString(path); err == nil {
		path = expanded
	}
	return strings.TrimSpace(path)
}
