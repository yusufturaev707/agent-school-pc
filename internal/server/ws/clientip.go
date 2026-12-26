package ws

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP — agent ulanishining tashqi (public) manzili.
//
// Server nginx ortida 127.0.0.1 da ishlaydi (deploy/nginx.conf): u holda haqiqiy manzil
// X-Real-IP sarlavhasida. Sarlavhaga FAQAT ulanish loopback'dan kelganda ishonamiz —
// to'g'ridan-to'g'ri ulangan mijoz uni soxtalashtira olmasin.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	peer = peer.Unmap()
	if peer.IsLoopback() {
		if real, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
			return real.Unmap().WithZone("").String()
		}
	}
	return peer.WithZone("").String()
}
