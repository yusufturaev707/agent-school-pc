package protocol

import (
	"path/filepath"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------- tashqi qurilmalar

// Peripheral.Kind qiymatlari.
const (
	PeriphKeyboard  = "keyboard"
	PeriphMouse     = "mouse"     // sichqoncha, touchpad
	PeriphStorage   = "storage"   // fleshka, tashqi disk, karta o'quvchi
	PeriphPhone     = "phone"     // MTP/PTP: telefon, planshet, fotoapparat
	PeriphCamera    = "camera"    // veb-kamera
	PeriphMonitor   = "monitor"   // monitor (ichki ekran ham)
	PeriphPrinter   = "printer"   // printer / MFU
	PeriphAudio     = "audio"     // USB / Bluetooth quloqchin, kolonka, mikrofon
	PeriphGamepad   = "gamepad"   // o'yin pulti
	PeriphScanner   = "scanner"   // skaner
	PeriphReader    = "reader"    // smart-karta, ID-karta o'quvchi
	PeriphBiometric = "biometric" // barmoq izi skaneri
	PeriphNetwork   = "network"   // USB Wi-Fi / Ethernet adapter, modem
	PeriphOther     = "other"
)

// PeripheralKinds — ruxsat etilgan turlar (server boshqasini "other" qiladi).
var PeripheralKinds = []string{
	PeriphKeyboard, PeriphMouse, PeriphStorage, PeriphPhone, PeriphCamera, PeriphMonitor, PeriphPrinter,
	PeriphAudio, PeriphGamepad, PeriphScanner, PeriphReader, PeriphBiometric, PeriphNetwork, PeriphOther,
}

// Peripheral.Bus qiymatlari.
const (
	BusUSB       = "usb"
	BusBluetooth = "bluetooth"
	BusInternal  = "internal" // noutbuk klaviaturasi, touchpad, ichki ekran, ichki kamera
	BusNetwork   = "network"  // tarmoq printeri
	BusDisplay   = "display"  // HDMI / DisplayPort / VGA
	BusOther     = "other"
)

// CapPeripherals — agent tashqi qurilmalarni yuboradi (Inventory.Caps).
const CapPeripherals = "peripherals"

// Peripheral — kompyuterga ulangan bitta tashqi qurilma (holat surati: hozir ulanganlar).
type Peripheral struct {
	// ID — shu kompyuter ichida barqaror identifikator (Windows: ContainerId yoki qurilma yo'li).
	// Bitta fizik qurilma (masalan, klaviatura + sichqoncha qabul qilgichi) har tur uchun alohida yoziladi.
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Vendor string `json:"vendor,omitempty"`
	Serial string `json:"serial,omitempty"`
	Bus    string `json:"bus,omitempty"`
	// USBID — "046D:C52B" (VID:PID): ishlab chiqaruvchi va modelni aniq bilish uchun.
	USBID         string `json:"usb_id,omitempty"`
	CapacityBytes uint64 `json:"capacity_bytes,omitempty"`
	// Detail — qo'shimcha qisqa ma'lumot: monitor "27″, 2021", printer "USB001, standart", fleshka "E: FAT32".
	Detail string `json:"detail,omitempty"`
}

// Key — qurilmani tanish kaliti (agent va server bir xil ishlatadi).
func (p Peripheral) Key() string { return p.Kind + ":" + p.ID }

// PeripheralList — ulangan qurilmalar surati va uning xeshi (o'zgarmasa qayta yuborilmaydi).
type PeripheralList struct {
	Hash  string       `json:"hash"`
	Items []Peripheral `json:"items"`
}

// ---------------------------------------------------------------- dastur ikonkalari

// Ikonka kalitlari: "exe:chrome.exe" (ishga tushadigan fayl nomi) yoki "sw:google chrome" (dastur nomi).
// Bitta dastur turli kompyuterlarda bir xil kalit oladi — server ikonkani bir marta saqlaydi.
const (
	IconKeyExe = "exe:"
	IconKeySw  = "sw:"
	// MaxIconBytes — bitta PNG chegarasi (48x48 odatda 2-6 KB).
	MaxIconBytes = 64 * 1024
	// IconSize — agent ajratadigan ikonka o'lchami (px). Panelda 24-40px ko'rsatiladi (retina uchun 48).
	IconSize = 48
)

var iconKeyRe = regexp.MustCompile(`^(exe|sw):[^\x00-\x1f]{1,200}$`)

// ValidIconKey — server tomonida tekshiruv.
func ValidIconKey(k string) bool { return iconKeyRe.MatchString(k) }

// ExeIconKey — "C:\...\Chrome.EXE" yoki "chrome.exe" -> "exe:chrome.exe".
func ExeIconKey(pathOrName string) string {
	name := strings.ToLower(strings.TrimSpace(pathOrName))
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return ""
	}
	return IconKeyExe + name
}

// IconKeyFor — o'rnatilgan dastur uchun kalit: DisplayIcon .exe bo'lsa uning nomi (shunda ishlatilgan
// dasturlar ro'yxatidagi "chrome.exe" bilan bir xil ikonka chiqadi), aks holda dastur nomi.
func IconKeyFor(name, iconSrc string) string {
	if path, _ := SplitIconSrc(iconSrc); strings.EqualFold(filepath.Ext(path), ".exe") && !installerPath(path) {
		// Uninstaller'lar (unins000.exe, uninstall.exe) — dasturning o'z ikonkasi emas
		if k := ExeIconKey(path); !strings.Contains(k, "unins") {
			return k
		}
	}
	n := strings.ToLower(strings.Join(strings.Fields(name), " "))
	if n == "" {
		return ""
	}
	if len(n) > 200 {
		n = n[:200]
	}
	return IconKeySw + n
}

// installerPath — o'rnatuvchining keshdagi nusxasi (WiX "Package Cache", MSI "Windows\Installer"):
// bu fayl dasturning o'zi emas — "exe:" kalitini olsa, boshqa dasturlarga noto'g'ri ikonka tarqaladi.
func installerPath(path string) bool {
	p := strings.ToLower(path)
	return strings.Contains(p, `\package cache\`) || strings.Contains(p, `\windows\installer\`) ||
		strings.Contains(p, `\installshield installation information\`)
}

// SplitIconSrc — registrdagi DisplayIcon qiymati: `"C:\a b\app.exe",-101` -> ("C:\a b\app.exe", -101).
func SplitIconSrc(src string) (path string, index int) {
	s := strings.TrimSpace(src)
	if i := strings.LastIndex(s, ","); i > 0 {
		if n, ok := parseInt(strings.TrimSpace(s[i+1:])); ok {
			s, index = strings.TrimSpace(s[:i]), n
		}
	}
	return strings.Trim(s, `"`), index
}

func parseInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' || n > 1<<20 {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

// IconRef — "shu kalitning ikonkasi shu xesh" (agent -> server).
type IconRef struct {
	Key    string `json:"key"`
	SHA256 string `json:"sha256"`
}

// IconCheckRequest — POST /api/agent/icons/check: server kalitlarni yozib qo'yadi va
// qaysi PNG'lar unda yo'qligini qaytaradi (IconCheckResponse) — faqat o'shalar yuklanadi.
type IconCheckRequest struct {
	Items []IconRef `json:"items"`
}

type IconCheckResponse struct {
	Missing []string `json:"missing"`
}

// IconUpload — POST /api/agent/icons (PNG base64 ko'rinishida JSON'da).
type IconUpload struct {
	Icons []IconData `json:"icons"`
}

type IconData struct {
	SHA256 string `json:"sha256"`
	PNG    []byte `json:"png"`
}
