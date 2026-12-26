package ws

import (
	"net/http"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		remote, real, want string
	}{
		{"127.0.0.1:51234", "84.54.70.12", "84.54.70.12"}, // nginx ortida
		{"[::1]:51234", "84.54.70.12", "84.54.70.12"},     // nginx ortida (IPv6 loopback)
		{"127.0.0.1:51234", "", "127.0.0.1"},              // sarlavhasiz lokal sinov
		{"213.230.64.5:40000", "1.2.3.4", "213.230.64.5"}, // to'g'ridan-to'g'ri: sarlavhaga ishonilmaydi
		{"[::ffff:10.0.0.7]:40000", "", "10.0.0.7"},
		{"127.0.0.1:1", "not-an-ip", "127.0.0.1"},
	}
	for _, c := range cases {
		r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
		if c.real != "" {
			r.Header.Set("X-Real-IP", c.real)
		}
		if got := ClientIP(r); got != c.want {
			t.Errorf("ClientIP(%q, %q) = %q, want %q", c.remote, c.real, got, c.want)
		}
	}
}
