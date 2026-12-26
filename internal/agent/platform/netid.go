package platform

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// NetIdentity — serverga chiqadigan (faol) tarmoq kartasi.
type NetIdentity struct {
	LocalIP string // ichki (LAN) IP, masalan 192.168.1.23
	MAC     string // shu kartaning MAC manzili, "AA:BB:CC:DD:EE:FF"
	Iface   string // karta nomi: "Ethernet", "Wi-Fi", "eth0" ...
}

// ActiveNet — server manziliga qaysi tarmoq kartasi orqali chiqilishini aniqlaydi.
//
// UDP "ulanish" hech qanday paket yubormaydi: OS faqat marshrut jadvalidan chiquvchi manzilni
// tanlaydi. Shu manzilga ega karta — faol karta (bir nechta karta, VPN yoki virtual adapter
// bo'lsa ham to'g'risi tanlanadi). Server nomi hal qilinmasa yoki server shu kompyuterning
// o'zida bo'lsa (loopback) — asosiy marshrut (internet) kartasi olinadi. Tarmoq yo'q — bo'sh.
func ActiveNet(serverURL string) NetIdentity {
	if u, err := url.Parse(serverURL); err == nil && u.Hostname() != "" {
		if ip := routeIP(u.Hostname()); ip != nil {
			return identityFor(ip)
		}
	}
	if ip := routeIP("1.1.1.1"); ip != nil {
		return identityFor(ip)
	}
	return NetIdentity{}
}

// routeIP — host'ga chiqishda OS tanlaydigan lokal manzil; loopback yoki aniqlanmasa — nil.
func routeIP(host string) net.IP {
	conn, err := net.DialTimeout("udp", net.JoinHostPort(host, "443"), 3*time.Second)
	if err != nil {
		return nil
	}
	defer conn.Close()
	local, _ := conn.LocalAddr().(*net.UDPAddr)
	if local == nil || local.IP.IsLoopback() || local.IP.IsUnspecified() {
		return nil
	}
	return local.IP
}

// identityFor — shu IP biriktirilgan karta nomi va MAC manzili.
func identityFor(ip net.IP) NetIdentity {
	out := NetIdentity{LocalIP: ip.String()}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				out.Iface = ifc.Name
				out.MAC = FormatMAC(ifc.HardwareAddr)
				return out
			}
		}
	}
	return out
}

// FormatMAC — "aa-bb-cc-dd-ee-ff" / "aa:bb:..." → "AA:BB:CC:DD:EE:FF"; bo'sh yoki nol — "".
func FormatMAC(hw net.HardwareAddr) string {
	if len(hw) == 0 {
		return ""
	}
	zero := true
	for _, b := range hw {
		if b != 0 {
			zero = false
			break
		}
	}
	if zero {
		return ""
	}
	return strings.ToUpper(hw.String())
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// normalizeUUID — "{4c4c4544-...}" → "4C4C4544-..."; ishlab chiqaruvchi to'ldirgichlari
// (hammasi 0 yoki F, "03000200-0400-0500-0006-000700080009") — "" (haqiqiy identifikator emas).
func normalizeUUID(s string) string {
	s = strings.ToUpper(strings.Trim(strings.TrimSpace(s), "{}"))
	if !uuidRe.MatchString(s) {
		return ""
	}
	hex := strings.ReplaceAll(s, "-", "")
	if strings.Trim(hex, "0") == "" || strings.Trim(hex, "F") == "" || s == "03000200-0400-0500-0006-000700080009" {
		return ""
	}
	return s
}

// uuidFromHex — 32 belgili hex (Linux /etc/machine-id) → UUID ko'rinishi.
func uuidFromHex(h string) string {
	h = strings.TrimSpace(h)
	if len(h) != 32 {
		return ""
	}
	return normalizeUUID(h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32])
}
