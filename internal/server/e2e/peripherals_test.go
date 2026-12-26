package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// sendAcked — xabarni yuboradi va server uni saqlaganini (ack) kutadi.
func sendAcked(t *testing.T, ctx context.Context, c *websocket.Conn, m protocol.Buffered, id string) {
	t.Helper()
	data, err := protocol.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
	for {
		_, reply, err := c.Read(ctx)
		if err != nil {
			t.Fatal("ack kelmadi:", err)
		}
		if strings.Contains(string(reply), id) {
			return
		}
	}
}

// Tashqi qurilmalar: birinchi surat tarixga yozilmaydi, keyingi ulanish/uzilishlar yoziladi.
func TestPeripherals(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dev := e.enroll("PC-USB")
	type view struct {
		Supported bool `json:"supported"`
		Items     []struct {
			Name      string `json:"name"`
			Connected bool   `json:"connected"`
		} `json:"items"`
		Events []struct {
			Name   string `json:"name"`
			Action string `json:"action"`
		} `json:"events"`
	}
	get := func() view {
		var v view
		e.call("GET", "/api/devices/"+dev.DeviceID+"/peripherals", "", nil, 200, &v)
		return v
	}
	if v := get(); v.Supported || v.Items == nil || v.Events == nil {
		t.Fatalf("eski agent: %+v (ro'yxatlar null emas, bo'sh bo'lishi kerak)", v)
	}

	c := e.rawAgent(ctx, dev)
	defer c.CloseNow()
	mouse := protocol.Peripheral{ID: "m1", Kind: protocol.PeriphMouse, Name: "Logitech M185", Bus: protocol.BusUSB, USBID: "046D:C52B"}
	flash := protocol.Peripheral{ID: "f1", Kind: protocol.PeriphStorage, Name: "Kingston 32GB", Bus: protocol.BusUSB, CapacityBytes: 32 << 30}
	base := time.Now().UTC().Add(-time.Hour)
	send := func(at time.Time, hash string, items ...protocol.Peripheral) {
		t.Helper()
		id := protocol.NewULID()
		sendAcked(t, ctx, c, protocol.Inventory{EventID: id, TS: at, Peripherals: &protocol.PeripheralList{Hash: hash, Items: items}, Caps: []string{protocol.CapPeripherals}}, id)
	}
	connected := func(v view) (out []string) {
		for _, it := range v.Items {
			if it.Connected {
				out = append(out, it.Name)
			}
		}
		slices.Sort(out)
		return out
	}

	send(base, "h1", mouse)
	if v := get(); !v.Supported || !slices.Equal(connected(v), []string{mouse.Name}) || len(v.Events) != 0 {
		t.Fatalf("birinchi surat: %+v", v)
	}
	send(base.Add(10*time.Minute), "h2", mouse, flash)
	send(base.Add(20*time.Minute), "h1", mouse)
	send(base.Add(5*time.Minute), "h2", mouse, flash) // buferda qolib ketgan eski surat
	v := get()
	if !slices.Equal(connected(v), []string{mouse.Name}) || len(v.Items) != 2 {
		t.Fatalf("fleshka sug'urilgan, lekin ro'yxat: %+v", v.Items)
	}
	if len(v.Events) != 2 || v.Events[0].Action != "disconnected" || v.Events[1].Action != "connected" || v.Events[0].Name != flash.Name {
		t.Fatalf("tarix (yangisi oldinda): %+v", v.Events)
	}
	e.call("GET", "/api/devices/"+dev.DeviceID+"/peripherals?events=501", "", nil, 422, nil)
}

// Ikonkalar: agent faqat yo'g'ini yuklaydi, soxta PNG qabul qilinmaydi, panel kalit bo'yicha topadi.
func TestAppIcons(t *testing.T) {
	e := setup(t)
	a, b := e.enroll("PC-ICON-A"), e.enroll("PC-ICON-B")
	icon := func(body string) protocol.IconData {
		png := append([]byte("\x89PNG\r\n\x1a\n"), body+e.suffix...)
		sum := sha256.Sum256(png)
		return protocol.IconData{SHA256: hex.EncodeToString(sum[:]), PNG: png}
	}
	chrome, shared := icon("chrome"), icon("umumiy")
	key := "exe:chrome" + e.suffix + ".exe"
	check := func(token string, refs ...protocol.IconRef) []string {
		t.Helper()
		var out protocol.IconCheckResponse
		e.call("POST", "/api/agent/icons/check", token, protocol.IconCheckRequest{Items: refs}, 200, &out)
		return out.Missing
	}
	upload := func(token string, want int, icons ...protocol.IconData) {
		t.Helper()
		e.call("POST", "/api/agent/icons", token, protocol.IconUpload{Icons: icons}, want, nil)
	}
	lookup := func(path string, keys ...string) map[string]string {
		t.Helper()
		var out struct {
			Icons map[string]string `json:"icons"`
		}
		e.call("POST", path, "", map[string]any{"keys": keys}, 200, &out)
		return out.Icons
	}

	missing := check(a.DeviceToken, protocol.IconRef{Key: key, SHA256: chrome.SHA256}, protocol.IconRef{Key: "sw:chrome" + e.suffix, SHA256: chrome.SHA256},
		protocol.IconRef{Key: "yomon-kalit", SHA256: shared.SHA256}, protocol.IconRef{Key: key, SHA256: "../../etc/passwd"})
	if !slices.Equal(missing, []string{chrome.SHA256}) {
		t.Fatalf("yetishmayotganlar: %v", missing)
	}
	fake := chrome
	fake.PNG = append([]byte("\x89PNG\r\n\x1a\n"), "boshqa rasm"...)
	upload(a.DeviceToken, 422, fake) // xesh mazmunga mos emas
	html := []byte("<script>")
	sum := sha256.Sum256(html)
	upload(a.DeviceToken, 422, protocol.IconData{SHA256: hex.EncodeToString(sum[:]), PNG: html})
	upload("begona-token", 401, chrome)
	upload(a.DeviceToken, 204, chrome)
	if left := check(b.DeviceToken, protocol.IconRef{Key: key, SHA256: chrome.SHA256}); len(left) != 0 {
		t.Fatalf("ikonka bor, lekin yana so'raldi: %v", left)
	}

	// B kompyuterida bu kalit yo'q — boshqa kompyuterniki ko'rinadi
	swKey := "sw:chrome" + e.suffix
	for _, path := range []string{"/api/devices/" + a.DeviceID + "/app-icons", "/api/devices/" + b.DeviceID + "/app-icons", "/api/app-icons/map"} {
		if got := lookup(path, key, swKey, "exe:yoq"+e.suffix, "yomon"); len(got) != 2 || got[key] != chrome.SHA256 || got[swKey] != chrome.SHA256 {
			t.Errorf("%s: %v", path, got)
		}
	}

	// Bitta rasm 5+ dasturda bir xil — bu o'rnatuvchining umumiy belgisi, dasturniki emas
	var refs []protocol.IconRef
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		refs = append(refs, protocol.IconRef{Key: "sw:dastur" + n + e.suffix, SHA256: shared.SHA256})
	}
	check(a.DeviceToken, refs...)
	upload(a.DeviceToken, 204, shared)
	if got := lookup("/api/devices/"+a.DeviceID+"/app-icons", refs[0].Key); len(got) != 0 {
		t.Errorf("umumiy belgi dastur ikonkasi sifatida ko'rsatildi: %v", got)
	}

	// PNG tokensiz ochiladi (<img>), lekin brauzer uni faqat rasm deb ko'radi
	resp, err := http.Get(e.srv.URL + "/api/app-icons/" + chrome.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !bytes.Equal(body, chrome.PNG) || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("PNG: %d %v", resp.StatusCode, resp.Header)
	}
	e.call("GET", "/api/app-icons/"+strings.Repeat("0", 64), "", nil, 404, nil)
	e.call("GET", "/api/app-icons/yomon", "", nil, 404, nil)
}
