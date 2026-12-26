package ipc

import (
	"context"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestClientSession(t *testing.T) {
	l, err := Listen(HelperEndpoint)
	if err != nil {
		t.Skip("pipe band (agent ishlab turibdi):", err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		if c, err := Dial(ctx, HelperEndpoint); err == nil {
			defer c.Close()
			<-ctx.Done()
		}
	}()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var want uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &want); err != nil {
		t.Fatal(err)
	}
	if got, ok := ClientSession(conn); !ok || got != want {
		t.Errorf("seans = %d, %v; kutilgan %d", got, ok, want)
	}
}
