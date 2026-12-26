package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Windows: tashqi qurilmalar uch manbadan yig'iladi.
//   - SetupAPI (Plug and Play daraxti): klaviatura, sichqoncha, kamera, audio, o'yin pulti, telefon...
//     Bitta fizik qurilma bir nechta "funksiya" beradi (masalan, qabul qilgich = klaviatura + sichqoncha);
//     ular ContainerId bo'yicha birlashtiriladi, nomi esa USB qurilmaning o'zi e'lon qilgan mahsulot
//     nomidan (BusReportedDeviceDesc) olinadi — "HID Keyboard Device" kabi drayver nomidan emas.
//   - WMI Win32_DiskDrive: fleshka va tashqi disklar (hajmi bilan).
//   - WMI root\wmi WmiMonitorID: monitor nomi, ishlab chiqaruvchisi, o'lchami (EDID).
//   - WMI Win32_Printer: o'rnatilgan printerlar (virtual "PDF/XPS/Fax"lar bundan mustasno).

var (
	modSetupAPI                   = windows.NewLazySystemDLL("setupapi.dll")
	procSetupDiGetDevicePropertyW = modSetupAPI.NewProc("SetupDiGetDevicePropertyW")
)

func devKey(guid string, pid uint32) windows.DEVPROPKEY {
	g, err := windows.GUIDFromString(guid)
	if err != nil {
		panic(err)
	}
	return windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID(g), PID: windows.DEVPROPID(pid)}
}

var (
	pkeyBusReportedDesc = devKey("{540b947e-8b40-45bc-a8a2-6a0b894cbda2}", 4)
	pkeyParent          = devKey("{4340a6c5-93fa-4706-972c-7b648008a5a7}", 8)
	pkeyContainerID     = devKey("{8c7ed206-3f8a-4827-b3ab-ae9e1faefc6c}", 2)
)

// internalContainer — kompyuterning o'zi (ichki qurilmalar shu konteynerda).
const internalContainer = "{00000000-0000-0000-ffff-ffffffffffff}"

type pnpNode struct {
	id, class, name, mfg, service, busDesc, parent, container string
}

func (n *pnpNode) enumerator() string {
	e, _, _ := strings.Cut(n.id, `\`)
	return e
}

func (n *pnpNode) internal() bool {
	return n.container == "" || n.container == internalContainer
}

func collectPeripherals(_ context.Context) ([]Peripheral, error) {
	var errs []error
	nodes, err := pnpNodes()
	if err != nil {
		errs = append(errs, err)
	}
	laptop := hasBattery()
	var out []Peripheral
	for _, n := range nodes {
		if p, ok := classify(n, nodes, laptop); ok {
			out = append(out, p)
		}
	}
	storage, err := usbStorage(nodes)
	if err != nil {
		errs = append(errs, err)
	}
	out = append(out, storage...)
	out = append(out, monitors()...)
	printers, err := printers()
	if err != nil {
		errs = append(errs, err)
	}
	out = append(out, printers...)
	return out, errors.Join(errs...)
}

// ---------------------------------------------------------------- PnP daraxti

func pnpNodes() (map[string]*pnpNode, error) {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return nil, fmt.Errorf("SetupDiGetClassDevsEx: %w", err)
	}
	defer set.Close()
	nodes := map[string]*pnpNode{}
	for i := 0; i < 20000; i++ {
		data, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			continue
		}
		id, err := set.DeviceInstanceID(data)
		if err != nil || id == "" {
			continue
		}
		n := &pnpNode{
			id:      strings.ToUpper(id),
			class:   regString(set, data, windows.SPDRP_CLASS),
			name:    regString(set, data, windows.SPDRP_FRIENDLYNAME),
			mfg:     regString(set, data, windows.SPDRP_MFG),
			service: strings.ToLower(regString(set, data, windows.SPDRP_SERVICE)),
		}
		if n.name == "" {
			n.name = regString(set, data, windows.SPDRP_DEVICEDESC)
		}
		if v, err := windows.SetupDiGetDeviceProperty(set, data, &pkeyBusReportedDesc); err == nil {
			n.busDesc, _ = v.(string)
		}
		if v, err := windows.SetupDiGetDeviceProperty(set, data, &pkeyParent); err == nil {
			p, _ := v.(string)
			n.parent = strings.ToUpper(p)
		}
		n.container = guidProperty(set, data, &pkeyContainerID)
		nodes[n.id] = n
	}
	return nodes, nil
}

func regString(set windows.DevInfo, data *windows.DevInfoData, prop windows.SPDRP) string {
	v, err := set.DeviceRegistryProperty(data, prop)
	if err != nil {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// guidProperty — DEVPROP_TYPE_GUID xususiyati (x/sys faqat matnli xususiyatlarni o'qiydi).
func guidProperty(set windows.DevInfo, data *windows.DevInfoData, key *windows.DEVPROPKEY) string {
	var typ uint32
	var g windows.GUID
	var size uint32
	r, _, _ := procSetupDiGetDevicePropertyW.Call(uintptr(set), uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&g)), unsafe.Sizeof(g), uintptr(unsafe.Pointer(&size)), 0)
	const devpropTypeGUID = 0x0000000D
	if r == 0 || typ != devpropTypeGUID {
		return ""
	}
	return strings.ToLower(g.String())
}

// usbRoot — funksiyadan yuqoriga qarab birinchi USB qurilmani topadi (interfeys "&MI_xx" bo'lsa — uning otasi).
func usbRoot(n *pnpNode, nodes map[string]*pnpNode) *pnpNode {
	cur := n
	for depth := 0; cur != nil && depth < 8; depth++ {
		if strings.HasPrefix(cur.id, `USB\VID_`) {
			if strings.Contains(cur.id, "&MI_") {
				if p := nodes[cur.parent]; p != nil && strings.HasPrefix(p.id, `USB\VID_`) {
					return p
				}
			}
			return cur
		}
		cur = nodes[cur.parent]
	}
	return nil
}

// classify — PnP funksiyasi qaysi tashqi qurilma turiga kiradi.
func classify(n *pnpNode, nodes map[string]*pnpNode, laptop bool) (Peripheral, bool) {
	enum := n.enumerator()
	switch enum {
	case "ROOT", "SWD", "HTREE", "UMB", "ACPI_HAL", "STORAGE", "SCSI", "USBSTOR", "DISPLAY", "MONITOR":
		// virtual (masofaviy ish stoli, Hyper-V), disklar va monitorlar — alohida manbalardan
		if !(enum == "SWD" && n.class == "WPD") {
			return Peripheral{}, false
		}
	}
	class := strings.ToLower(n.class)
	lname := strings.ToLower(n.name)
	usb := usbRoot(n, nodes)
	bt := strings.HasPrefix(enum, "BTH") || strings.Contains(n.id, "{00001124-") || strings.Contains(n.id, "{00001812-")

	var kind string
	switch {
	case class == "keyboard":
		kind = protocol.PeriphKeyboard
	case class == "mouse":
		kind = protocol.PeriphMouse
	case class == "camera" || (class == "image" && n.service == "usbvideo"):
		kind = protocol.PeriphCamera
	case class == "image":
		kind = protocol.PeriphScanner
	case class == "wpd":
		// Telefon/planshet (MTP). Fleshka hajmlari ham WPD bo'lib chiqadi — ular disk sifatida olinadi.
		if strings.Contains(n.id, "USBSTOR") || strings.Contains(n.id, "_??_STORAGE") || usb == nil {
			return Peripheral{}, false
		}
		kind = protocol.PeriphPhone
	case class == "androidusbdeviceclass":
		kind = protocol.PeriphPhone
	case class == "media" && (usb != nil || bt) && !strings.Contains(lname, "bluetooth"):
		kind = protocol.PeriphAudio
	case class == "xnacomposite" || class == "xboxcomposite" ||
		(class == "hidclass" && (strings.Contains(lname, "game controller") || strings.Contains(lname, "gamepad") || strings.Contains(lname, "joystick"))):
		kind = protocol.PeriphGamepad
	case class == "biometric":
		kind = protocol.PeriphBiometric
	case class == "smartcardreader":
		kind = protocol.PeriphReader
	case (class == "net" || class == "modem") && usb != nil:
		kind = protocol.PeriphNetwork
	case (class == "ports" || class == "usbdevice") && usb != nil:
		kind = protocol.PeriphOther
	default:
		return Peripheral{}, false
	}

	p := Peripheral{Kind: kind, Bus: protocol.BusOther}
	switch {
	case bt:
		p.Bus = protocol.BusBluetooth
	case usb != nil && !n.internal():
		p.Bus = protocol.BusUSB
	case n.internal():
		p.Bus = protocol.BusInternal
	case usb != nil:
		p.Bus = protocol.BusUSB
	}
	if p.Bus == protocol.BusInternal {
		switch kind {
		case protocol.PeriphKeyboard, protocol.PeriphMouse:
			// Stol kompyuterlarida PS/2 kontrolleri "Standard PS/2 Keyboard"ni doim ko'rsatadi —
			// faqat noutbukda (batareya bor) bu haqiqiy ichki klaviatura/touchpad.
			if !laptop {
				return Peripheral{}, false
			}
		case protocol.PeriphPhone, protocol.PeriphNetwork, protocol.PeriphOther, protocol.PeriphAudio:
			return Peripheral{}, false
		}
	}

	// Nom va ishlab chiqaruvchi: USB qurilmaning o'z mahsulot nomi > funksiya nomi > tur nomi
	idSrc := n.id
	if usb != nil {
		idSrc = usb.id
	}
	vid, pid := usbIDs(idSrc)
	if vid == "" {
		vid, pid = usbIDs(n.id)
	}
	if vid != "" {
		p.USBID = vid + ":" + pid
		p.Vendor = usbVendorName(vid)
	}
	var candidates []string
	if usb != nil {
		candidates = append(candidates, usb.busDesc)
	}
	candidates = append(candidates, n.busDesc, n.name)
	if usb != nil {
		candidates = append(candidates, usb.name)
	}
	for _, c := range candidates {
		if c = cleanDeviceName(c); c != "" && !isGenericName(c) {
			p.Name = c
			break
		}
	}
	if p.Name == "" {
		p.Name = genericName(kind)
		if p.Bus == protocol.BusInternal {
			switch kind {
			case protocol.PeriphKeyboard:
				p.Name = "Ichki klaviatura"
			case protocol.PeriphMouse:
				p.Name = "Sensorli panel (touchpad)"
			case protocol.PeriphCamera:
				p.Name = "Ichki kamera"
			}
		}
	}
	if p.Vendor == "" && !genericMfg(n.mfg) {
		p.Vendor = n.mfg
	}
	if p.Vendor != "" && strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(p.Vendor)+" ") {
		p.Name = strings.TrimSpace(p.Name[len(p.Vendor):]) // "Logitech USB Receiver" -> "USB Receiver" (brend alohida)
	}

	// Barqaror ID: tashqi qurilma — ContainerId (bir fizik qurilma), ichki — qurilma yo'li
	switch {
	case !n.internal():
		p.ID = n.container
	case usb != nil:
		p.ID = usb.id
	default:
		p.ID = n.id
	}
	if usb != nil {
		if _, serial, ok := strings.Cut(strings.TrimPrefix(usb.id, `USB\`), `\`); ok && !strings.Contains(serial, "&") {
			p.Serial = serial
		}
	}
	return p, true
}

// genericMfg — drayver provayderi (qurilma ishlab chiqaruvchisi emas).
func genericMfg(m string) bool {
	l := strings.ToLower(m)
	return l == "" || strings.HasPrefix(l, "(standard") || strings.HasPrefix(l, "(generic") ||
		l == "microsoft" || l == "generic" || strings.Contains(l, "standard system devices") || strings.HasPrefix(l, "(")
}

// ---------------------------------------------------------------- disk, monitor, printer (WMI)

type win32USBDisk struct {
	Model         string
	PNPDeviceID   string
	Size          uint64
	MediaType     string
	InterfaceType string
	SerialNumber  string
}

type win32VolumeLetter struct {
	DeviceID   string
	VolumeName string
	FileSystem string
	DriveType  uint32
}

func usbStorage(nodes map[string]*pnpNode) ([]Peripheral, error) {
	var disks []win32USBDisk
	q := wmi.CreateQuery(&disks, "WHERE InterfaceType = 'USB' OR MediaType LIKE 'External%' OR MediaType LIKE 'Removable%'", "Win32_DiskDrive")
	if err := wmi.Query(q, &disks); err != nil {
		return nil, fmt.Errorf("WMI Win32_DiskDrive: %w", err)
	}
	var out []Peripheral
	for _, d := range disks {
		if d.Size == 0 { // bo'sh karta o'quvchi uyasi
			continue
		}
		vendor, serial := usbStorageInfo(d.PNPDeviceID)
		if s := cleanSerial(d.SerialNumber); s != "" {
			serial = s
		}
		p := Peripheral{
			Kind: protocol.PeriphStorage, Name: cleanDeviceName(d.Model), Bus: protocol.BusUSB,
			CapacityBytes: d.Size, Serial: serial, Vendor: vendor, ID: strings.ToUpper(d.PNPDeviceID),
		}
		if strings.HasPrefix(strings.ToLower(d.MediaType), "external") {
			p.Detail = "Tashqi disk"
		} else {
			p.Detail = "Fleshka / xotira kartasi"
		}
		if n := nodes[strings.ToUpper(d.PNPDeviceID)]; n != nil {
			if !n.internal() {
				p.ID = n.container
			}
			if usb := usbRoot(n, nodes); usb != nil {
				if vid, pid := usbIDs(usb.id); vid != "" {
					p.USBID = vid + ":" + pid
					if v := usbVendorName(vid); v != "" && p.Vendor == "" {
						p.Vendor = v
					}
				}
				if c := cleanDeviceName(usb.busDesc); c != "" && !isGenericName(c) && isGenericName(p.Name) {
					p.Name = c
				}
			}
		}
		if p.Vendor != "" && strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(p.Vendor)+" ") {
			p.Name = strings.TrimSpace(p.Name[len(p.Vendor):])
		}
		out = append(out, p)
	}
	return out, nil
}

type wmiMonitorID struct {
	Active            bool
	InstanceName      string
	ManufacturerName  []int32
	UserFriendlyName  []int32
	SerialNumberID    []int32
	YearOfManufacture int32
}

type wmiMonitorBasicDisplayParams struct {
	InstanceName           string
	MaxHorizontalImageSize uint8
	MaxVerticalImageSize   uint8
}

type wmiMonitorConnectionParams struct {
	InstanceName          string
	VideoOutputTechnology uint32
}

func edidString(v []int32) string {
	var b strings.Builder
	for _, c := range v {
		if c <= 0 {
			break
		}
		if c >= 32 && c < 127 {
			b.WriteByte(byte(c))
		}
	}
	return strings.TrimSpace(b.String())
}

// connectorName — D3DKMDT_VIDEO_OUTPUT_TECHNOLOGY.
func connectorName(t uint32) (name string, internal bool) {
	switch t {
	case 0:
		return "VGA", false
	case 4:
		return "DVI", false
	case 5:
		return "HDMI", false
	case 6, 11, 13, 0x80000000:
		return "", true // LVDS, eDP, ichki ulanish
	case 10:
		return "DisplayPort", false
	case 12, 14:
		return "UDI", false
	case 15:
		return "Miracast", false
	case 16:
		return "USB-C", false
	}
	return "", false
}

func monitors() []Peripheral {
	const ns = `root\wmi`
	var ids []wmiMonitorID
	if err := wmi.QueryNamespace(wmi.CreateQuery(&ids, "", "WmiMonitorID"), &ids, ns); err != nil {
		return nil // WMI EDID provayderi yo'q (masalan, virtual mashina) — monitorlarsiz davom etamiz
	}
	var params []wmiMonitorBasicDisplayParams
	_ = wmi.QueryNamespace(wmi.CreateQuery(&params, "", "WmiMonitorBasicDisplayParams"), &params, ns)
	var conns []wmiMonitorConnectionParams
	_ = wmi.QueryNamespace(wmi.CreateQuery(&conns, "", "WmiMonitorConnectionParams"), &conns, ns)
	size := map[string][2]int{}
	for _, p := range params {
		size[p.InstanceName] = [2]int{int(p.MaxHorizontalImageSize), int(p.MaxVerticalImageSize)}
	}
	conn := map[string]uint32{}
	for _, c := range conns {
		conn[c.InstanceName] = c.VideoOutputTechnology
	}
	var out []Peripheral
	for _, m := range ids {
		if !m.Active {
			continue
		}
		code := edidString(m.ManufacturerName)
		p := Peripheral{
			Kind: protocol.PeriphMonitor, Name: edidString(m.UserFriendlyName), Vendor: monitorVendorName(code),
			Serial: edidString(m.SerialNumberID), Bus: protocol.BusDisplay, ID: strings.ToUpper(m.InstanceName),
		}
		// "DISPLAY\SAM0F9B\5&2c03a83e&0&UID4352_0" -> "DISPLAY\SAM0F9B" + serial: monitor boshqa portga ulansa ham o'sha qurilma
		if parts := strings.Split(p.ID, `\`); len(parts) >= 2 && p.Serial != "" && p.Serial != "0" {
			p.ID = parts[0] + `\` + parts[1] + `\` + p.Serial
		}
		cname, internal := "", false
		if t, ok := conn[m.InstanceName]; ok {
			cname, internal = connectorName(t)
		}
		if internal {
			p.Bus = protocol.BusInternal
			if p.Name == "" {
				p.Name = "Ichki ekran"
			}
		}
		s := size[m.InstanceName]
		p.Detail = monitorDetail(diagonalInches(s[0], s[1]), cname, int(m.YearOfManufacture))
		out = append(out, p)
	}
	return out
}

type win32Printer struct {
	Name        string
	DriverName  string
	PortName    string
	Network     bool
	Default     bool
	WorkOffline bool
}

// virtualPrinter — "Microsoft Print to PDF", XPS, OneNote, Fax va PDF yaratuvchilar.
func virtualPrinter(p win32Printer) bool {
	all := strings.ToLower(p.Name + " " + p.DriverName + " " + p.PortName)
	for _, w := range []string{"pdf", "xps", "onenote", "fax", "send to", "print to", "anydesk", "teamviewer", "snagit", "document writer"} {
		if strings.Contains(all, w) {
			return true
		}
	}
	port := strings.ToUpper(p.PortName)
	return port == "NUL:" || port == "PORTPROMPT:" || port == "FILE:" || strings.HasPrefix(port, "SHRFAX")
}

func printers() ([]Peripheral, error) {
	var list []win32Printer
	if err := wmi.Query(wmi.CreateQuery(&list, "", "Win32_Printer"), &list); err != nil {
		return nil, fmt.Errorf("WMI Win32_Printer: %w", err)
	}
	var out []Peripheral
	for _, pr := range list {
		if virtualPrinter(pr) {
			continue
		}
		p := Peripheral{Kind: protocol.PeriphPrinter, Name: pr.Name, ID: "printer:" + strings.ToLower(pr.Name), Bus: protocol.BusOther}
		port := strings.ToUpper(pr.PortName)
		switch {
		case pr.Network || strings.HasPrefix(port, "IP_") || strings.HasPrefix(port, "WSD") || strings.HasPrefix(port, `\\`) ||
			strings.HasPrefix(port, "HTTP") || strings.Count(port, ".") == 3:
			p.Bus = protocol.BusNetwork
		case strings.HasPrefix(port, "USB"):
			p.Bus = protocol.BusUSB
		}
		var d []string
		if pr.DriverName != "" && !strings.EqualFold(pr.DriverName, pr.Name) {
			d = append(d, pr.DriverName)
		}
		if pr.Default {
			d = append(d, "standart printer")
		}
		if pr.WorkOffline {
			d = append(d, "oflayn")
		}
		p.Detail = strings.Join(d, " · ")
		out = append(out, p)
	}
	return out, nil
}

type win32Battery struct{ DeviceID string }

func hasBattery() bool {
	var b []win32Battery
	return wmi.Query(wmi.CreateQuery(&b, "", "Win32_Battery"), &b) == nil && len(b) > 0
}
