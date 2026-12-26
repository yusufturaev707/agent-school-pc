package wsclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/buffer"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/events"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// fakeServer — ulanishlarni qabul qiladi, qabul qilingan hodisalar va yopilish sababini aytadi.
type fakeServer struct {
	connected chan struct{}
	power     chan string // power hodisalari turi
	closed    chan string // yopilish sababi
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	if _, _, err := c.Read(r.Context()); err != nil { // auth
		return
	}
	ok, _ := protocol.Encode(protocol.AuthOK{})
	_ = c.Write(r.Context(), websocket.MessageText, ok)
	f.connected <- struct{}{}
	for {
		_, data, err := c.Read(r.Context())
		if err != nil {
			var ce websocket.CloseError
			errors.As(err, &ce)
			f.closed <- ce.Reason
			return
		}
		if m, _ := protocol.Decode(data); m != nil {
			if ev, ok := m.(protocol.Event); ok && ev.Kind == protocol.KindPower {
				f.power <- string(ev.Payload)
			}
		}
	}
}

func recv[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("kutilgan, lekin kelmadi: %s", what)
		panic("unreachable")
	}
}

// Uyqu / o'chish: hodisa ketadi, ulanish sababi bilan yopiladi, Resume'gacha qayta ulanmaydi.
func TestSuspendClosesWithReasonAndWaitsForResume(t *testing.T) {
	f := &fakeServer{connected: make(chan struct{}, 8), power: make(chan string, 8), closed: make(chan string, 8)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	buf, err := buffer.Open(filepath.Join(t.TempDir(), "buffer.db"), 1<<20, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	c := New(Options{
		URL: "ws" + strings.TrimPrefix(srv.URL, "http"), Buffer: buf, Log: log,
		HeartbeatInterval: func() time.Duration { return 30 * time.Second },
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	for _, reason := range []string{protocol.CloseReasonShutdown, protocol.CloseReasonSleep} {
		recv(t, f.connected, "ulanish")
		(&events.Emitter{Buffer: buf, Log: log}).EmitAt(protocol.KindPower, time.Now(), protocol.PowerPayload{Kind: reason})
		c.Suspend(reason)
		if got := recv(t, f.closed, "yopilish"); got != reason {
			t.Fatalf("yopilish sababi %q, kutilgan %q", got, reason)
		}
		for found := false; !found; { // hodisa yopilishdan OLDIN yetib kelgan (oldingisi qayta yuborilishi mumkin)
			select {
			case p := <-f.power:
				found = strings.Contains(p, reason)
			default:
				t.Fatalf("%q hodisasi yopilishdan oldin yuborilmadi", reason)
			}
		}
		select {
		case <-f.connected:
			t.Fatal("Resume'dan oldin qayta ulandi — server kompyuterni yana online deb belgilaydi")
		case <-time.After(1500 * time.Millisecond): // minBackoff'dan uzunroq
		}
		c.Resume()
	}
	recv(t, f.connected, "Resume'dan keyingi ulanish")
	c.Resume() // Suspend'siz Resume zararsiz
}
