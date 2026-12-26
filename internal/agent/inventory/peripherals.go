package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Peripheral — kompyuterga ulangan tashqi qurilma (protocol bilan bir xil).
type Peripheral = protocol.Peripheral

// CollectPeripherals — hozir ulangan tashqi qurilmalar: klaviatura, sichqoncha, fleshka, kamera,
// monitor, printer, quloqchin, o'yin pulti va boshqalar. Oddiy huquq yetarli (Collector chaqiradi).
// Natija tartiblangan va bir xil kalitlar birlashtirilgan — xesh barqaror bo'lsin.
func CollectPeripherals(ctx context.Context) ([]Peripheral, error) {
	list, err := collectPeripherals(ctx)
	return NormalizePeripherals(list), err
}

// NormalizePeripherals — bo'sh joylarni tozalaydi, takrorlarni olib tashlaydi, tartiblaydi.
func NormalizePeripherals(list []Peripheral) []Peripheral {
	seen := make(map[string]int, len(list))
	out := make([]Peripheral, 0, len(list))
	for _, p := range list {
		p.Name = strings.Join(strings.Fields(p.Name), " ")
		p.Vendor = strings.TrimSpace(p.Vendor)
		p.Serial = cleanSerial(p.Serial)
		p.Detail = strings.TrimSpace(p.Detail)
		p.ID = strings.TrimSpace(p.ID)
		if p.ID == "" || p.Kind == "" {
			continue
		}
		if p.Name == "" {
			p.Name = genericName(p.Kind)
		}
		if i, ok := seen[p.Key()]; ok { // bir fizik qurilmaning bir nechta interfeysi
			out[i] = mergePeripheral(out[i], p)
			continue
		}
		seen[p.Key()] = len(out)
		out = append(out, p)
	}
	out = dropReceiverTwins(out)
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// dropReceiverTwins — simsiz sichqoncha qabul qilgichi qo'shimcha tugmalar uchun "klaviatura"
// interfeysini ham e'lon qiladi (va aksincha). Nomida faqat "mouse" bo'lsa — klaviatura yozuvi
// olib tashlanadi; faqat "keyboard" bo'lsa — sichqoncha. Noaniq bo'lsa ("Receiver") ikkalasi qoladi.
func dropReceiverTwins(list []Peripheral) []Peripheral {
	kinds := map[string]map[string]bool{}
	for _, p := range list {
		if kinds[p.ID] == nil {
			kinds[p.ID] = map[string]bool{}
		}
		kinds[p.ID][p.Kind] = true
	}
	out := list[:0]
	for _, p := range list {
		k := kinds[p.ID]
		if k[protocol.PeriphKeyboard] && k[protocol.PeriphMouse] {
			n := strings.ToLower(p.Name)
			mouse := strings.Contains(n, "mouse")
			kbd := strings.Contains(n, "keyboard")
			if (p.Kind == protocol.PeriphKeyboard && mouse && !kbd) || (p.Kind == protocol.PeriphMouse && kbd && !mouse) {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func mergePeripheral(a, b Peripheral) Peripheral {
	if isGenericName(a.Name) && !isGenericName(b.Name) {
		a.Name = b.Name
	}
	if a.Vendor == "" {
		a.Vendor = b.Vendor
	}
	if a.Serial == "" {
		a.Serial = b.Serial
	}
	if a.USBID == "" {
		a.USBID = b.USBID
	}
	if a.Detail == "" {
		a.Detail = b.Detail
	}
	if b.CapacityBytes > a.CapacityBytes {
		a.CapacityBytes = b.CapacityBytes
	}
	return a
}

// PeripheralsHash — ro'yxat o'zgarganini bilish uchun (o'zgarmasa serverga yuborilmaydi).
func PeripheralsHash(list []Peripheral) string {
	h := sha256.New()
	for _, p := range list {
		fmt.Fprintf(h, "%s|%s|%s|%s|%d|%s\n", p.Key(), p.Name, p.Vendor, p.Bus, p.CapacityBytes, p.Detail)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// genericNames — drayver beradigan umumiy nomlar: haqiqiy model nomi topilsa, ular almashtiriladi.
var genericNames = []string{
	"hid keyboard device", "hid-compliant mouse", "hid-compliant device", "usb input device",
	"usb composite device", "usb mass storage device", "usb video device", "usb audio device",
	"hid-compliant consumer control device", "hid-compliant system controller", "hid-compliant vendor-defined device",
	"standard ps/2 keyboard", "ps/2 compatible mouse", "generic pnp monitor", "generic monitor",
	"usb printing support", "usb device", "unknown usb device", "usb-hid", "usb receiver",
	"hid-compliant game controller", "hid-compliant touch pad", "usb disk", "mass storage device",
	"composite device", "wireless device", "2.4g wireless device", "2.4g receiver", "usb keyboard",
	"usb optical mouse", "usb mouse", "gaming mouse", "gaming keyboard", "camera", "webcam", "usb camera",
	"hd webcam", "usb2.0 camera", "usb 2.0 camera", "usb2.0 hd uvc webcam", "general usb flash disk",
	"usb flash disk", "flash disk", "mass storage", "generic flash disk", "storage device",
}

func isGenericName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimSuffix(n, " usb device")
	if n == "" {
		return true
	}
	for _, g := range genericNames {
		if n == g {
			return true
		}
	}
	return false
}

// genericName — nom umuman topilmasa (o'zbekcha tur nomi).
func genericName(kind string) string {
	switch kind {
	case protocol.PeriphKeyboard:
		return "Klaviatura"
	case protocol.PeriphMouse:
		return "Sichqoncha"
	case protocol.PeriphStorage:
		return "USB xotira"
	case protocol.PeriphPhone:
		return "Telefon / planshet"
	case protocol.PeriphCamera:
		return "Veb-kamera"
	case protocol.PeriphMonitor:
		return "Monitor"
	case protocol.PeriphPrinter:
		return "Printer"
	case protocol.PeriphAudio:
		return "Audio qurilma"
	case protocol.PeriphGamepad:
		return "O'yin pulti"
	case protocol.PeriphScanner:
		return "Skaner"
	case protocol.PeriphReader:
		return "Karta o'quvchi"
	case protocol.PeriphBiometric:
		return "Barmoq izi skaneri"
	case protocol.PeriphNetwork:
		return "Tarmoq adapteri"
	}
	return "USB qurilma"
}

// usbVendors — USB-IF ro'yxatidan maktab kompyuterlarida eng ko'p uchraydiganlari (VID -> nom).
// Arzon klaviatura/sichqonchalardagi chip ishlab chiqaruvchilari (Holtek, Sinowealth, PixArt, Microdia...)
// ataylab yo'q: ular brend emas — panelda noto'g'ri "ishlab chiqaruvchi" ko'rinmasin.
var usbVendors = map[string]string{
	"03F0": "HP", "0408": "Quanta", "0409": "NEC", "040A": "Kodak", "0411": "Buffalo", "041E": "Creative",
	"043D": "Lexmark", "0458": "Genius", "045E": "Microsoft", "046D": "Logitech",
	"0471": "Philips", "047F": "Poly", "0480": "Toshiba", "0482": "Kyocera", "04A9": "Canon",
	"04B8": "Epson", "04CA": "Lite-On", "04E8": "Samsung", "04F2": "Chicony", "04F3": "Elan",
	"04F9": "Brother", "0502": "Acer", "054C": "Sony", "056A": "Wacom", "057E": "Nintendo",
	"058F": "Alcor Micro", "05AC": "Apple", "05C6": "Qualcomm", "05CA": "Ricoh",
	"0624": "Avocent", "0644": "TEAC", "067B": "Prolific", "06CB": "Synaptics",
	"0781": "SanDisk", "07AB": "Freecom", "0846": "Netgear", "08BB": "Texas Instruments", "08FF": "AuthenTec",
	"090C": "Silicon Motion", "0951": "Kingston", "0930": "Toshiba", "0955": "NVIDIA",
	"0A12": "Cambridge Silicon Radio", "0A5C": "Broadcom", "0B05": "ASUS", "0B0E": "Jabra",
	"0BC2": "Seagate", "0BDA": "Realtek", "0CF3": "Qualcomm Atheros",
	"0D8C": "C-Media", "0DB0": "MSI", "0E0F": "VMware", "0E8D": "MediaTek", "0FCE": "Sony Ericsson",
	"1004": "LG", "1005": "Apacer", "1038": "SteelSeries", "1044": "Gigabyte", "1050": "Yubico", "1058": "Western Digital",
	"1149": "Kye Systems",
	"12D1": "Huawei", "13D3": "IMC Networks", "13FE": "Phison", "1462": "MSI", "148F": "Ralink", "1532": "Razer",
	"152D": "JMicron", "154B": "PNY", "1630": "2Wire", "17EF": "Lenovo", "18A5": "Verbatim", "18D1": "Google",
	"1908": "GEMBIRD", "19D2": "ZTE", "1A86": "QinHeng (CH340)",
	"1B1C": "Corsair", "1EA7": "SHARKOON", "1F75": "Innostor",
	"2117": "Ingenic", "2357": "TP-Link", "2385": "Kingston", "2516": "Cooler Master", "2717": "Xiaomi",
	"2A70": "OnePlus", "2B89": "Rapoo", "24AE": "Rapoo", "28DE": "Valve", "2C7C": "Quectel",
	"3434": "Keychron", "3554": "VGN", "0D62": "Darfon", "2EA8": "Fantech", "09DA": "A4Tech", "1915": "Nordic", "413C": "Dell", "8087": "Intel", "8564": "Transcend", "1E7D": "ROCCAT",
	"0E6F": "PDP", "0F0D": "HORI", "2DC8": "8BitDo", "0079": "DragonRise", "11C0": "Betop", "1BAD": "Harmonix",
	"03EB": "Atmel", "2341": "Arduino", "2A03": "Arduino", "1366": "SEGGER", "0483": "STMicroelectronics",
	"1395": "EPOS", "0FD9": "Elgato", "1D6B": "Linux Foundation", "0D49": "Maxtor", "174C": "ASMedia",
	"0BB4": "HTC", "22B8": "Motorola", "2207": "Rockchip", "1F3A": "Allwinner", "2C4E": "Mercusys",
}

// usbVendorName — "046d" yoki "046D" -> "Logitech" (bo'lmasa "").
func usbVendorName(vid string) string { return usbVendors[strings.ToUpper(vid)] }

// Windows qurilma yo'lidan VID/PID: USB\VID_046D&PID_C52B, HID\VID_046D&PID_C52B&MI_00,
// Bluetooth: HID\{00001124-...}_VID&0002046D_PID&B342, BTHLE: ..._Dev_VID&02046d_PID&b023_...
var (
	reUSBIDs = regexp.MustCompile(`(?i)VID_([0-9A-F]{4})&PID_([0-9A-F]{4})`)
	reBTIDs  = regexp.MustCompile(`(?i)VID&[0-9A-F]{0,4}?([0-9A-F]{4})_PID&([0-9A-F]{4})`)
)

// usbIDs — qurilma yo'lidan "046D", "C52B".
func usbIDs(instanceID string) (vid, pid string) {
	if m := reUSBIDs.FindStringSubmatch(instanceID); m != nil {
		return strings.ToUpper(m[1]), strings.ToUpper(m[2])
	}
	if m := reBTIDs.FindStringSubmatch(instanceID); m != nil {
		return strings.ToUpper(m[1]), strings.ToUpper(m[2])
	}
	return "", ""
}

// monitorVendors — EDID'dagi 3 harfli PNP kod -> ishlab chiqaruvchi.
var monitorVendors = map[string]string{
	"AAC": "AcerView", "ACR": "Acer", "AOC": "AOC", "API": "Acer", "APP": "Apple", "AUO": "AU Optronics", "AUS": "ASUS",
	"BNQ": "BenQ", "BOE": "BOE", "CMN": "Innolux", "CMO": "Chi Mei", "CPQ": "Compaq", "DEL": "Dell", "DELL": "Dell",
	"EIZ": "EIZO", "ENC": "EIZO", "GBT": "Gigabyte", "GSM": "LG", "HKC": "HKC", "HPN": "HP", "HSD": "HannStar",
	"HWP": "HP", "HWV": "Huawei", "IFS": "InFocus", "IIY": "iiyama", "IVM": "iiyama", "IVO": "InfoVision", "KTC": "KTC",
	"LEN": "Lenovo", "LGD": "LG Display", "LPL": "LG Philips", "MEI": "Panasonic", "MSI": "MSI", "MS_": "Panasonic",
	"NEC": "NEC", "PHL": "Philips", "SAM": "Samsung", "SDC": "Samsung Display", "SEC": "Samsung", "SHP": "Sharp",
	"SNY": "Sony", "TCL": "TCL", "TOS": "Toshiba", "TSB": "Toshiba", "VSC": "ViewSonic", "XMI": "Xiaomi", "HIQ": "Hyundai",
	"PGS": "Princeton", "ACI": "ASUS", "BBY": "Insignia", "SKG": "Skyworth", "HRE": "Haier", "HAI": "Haier",
	"CHD": "ChangHong", "PNS": "Pixio", "MAX": "Belinea", "FUS": "Fujitsu", "LKM": "Ilyama",
}

// monitorVendorName — "SAM" -> "Samsung".
func monitorVendorName(code string) string {
	if v := monitorVendors[strings.ToUpper(strings.TrimSpace(code))]; v != "" {
		return v
	}
	return strings.ToUpper(strings.TrimSpace(code))
}

// diagonalInches — EDID o'lchami (sm) -> dioganal dyuymda (0.5 ga yaxlitlangan), masalan 23.8 -> 24.
func diagonalInches(wCM, hCM int) float64 {
	if wCM <= 0 || hCM <= 0 || wCM > 500 || hCM > 500 {
		return 0
	}
	d := math.Sqrt(float64(wCM*wCM+hCM*hCM)) / 2.54
	return math.Round(d*2) / 2
}

// monitorDetail — "27″ · HDMI · 2021".
func monitorDetail(inches float64, conn string, year int) string {
	var parts []string
	if inches > 0 {
		parts = append(parts, strconv.FormatFloat(inches, 'f', -1, 64)+"″")
	}
	if conn != "" {
		parts = append(parts, conn)
	}
	if year >= 1995 && year <= 2100 {
		parts = append(parts, strconv.Itoa(year))
	}
	return strings.Join(parts, " · ")
}

// usbStorageInfo — "USBSTOR\DISK&VEN_KINGSTON&PROD_DATATRAVELER_3.0&REV_PMAP\E0D55EA5&0" -> vendor, serial.
func usbStorageInfo(pnpID string) (vendor, serial string) {
	parts := strings.Split(pnpID, `\`)
	if len(parts) >= 2 {
		for _, f := range strings.Split(parts[1], "&") {
			if v, ok := strings.CutPrefix(strings.ToUpper(f), "VEN_"); ok {
				vendor = strings.TrimSpace(strings.ReplaceAll(v, "_", " "))
			}
		}
	}
	if len(parts) >= 3 {
		s := parts[2]
		if i := strings.LastIndex(s, "&"); i > 0 && len(s)-i <= 3 { // "...&0" qo'shimchasi
			s = s[:i]
		}
		if !strings.Contains(s, "&") {
			serial = s
		}
	}
	switch strings.ToUpper(vendor) {
	case "GENERIC", "USB", "MASS", "USB2.0", "": // drayver yozgan umumiy qiymatlar
		vendor = ""
	}
	return vendor, serial
}

// cleanDeviceName — " USB Device", "(R)", "(TM)" va ortiqcha bo'sh joylarni olib tashlaydi.
func cleanDeviceName(s string) string {
	s = strings.NewReplacer("(R)", "", "(r)", "", "(TM)", "", "(tm)", "", "®", "", "™", "").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	for _, suf := range []string{" USB Device", " SCSI Disk Device", " USB Mass Storage Device"} {
		if strings.HasSuffix(strings.ToLower(s), strings.ToLower(suf)) {
			s = s[:len(s)-len(suf)]
		}
	}
	return strings.TrimSpace(s)
}
