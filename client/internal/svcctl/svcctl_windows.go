package svcctl

import (
	"fmt"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func open(name string) (*mgr.Mgr, *mgr.Service, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, nil, err
	}
	s, err := m.OpenService(name)
	if err != nil {
		m.Disconnect()
		return nil, nil, err
	}
	return m, s, nil
}

func Query(name string) (Status, error) {
	m, s, err := open(name)
	if err != nil {
		return Status{}, err
	}
	defer m.Disconnect()
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return Status{}, err
	}
	return Status{Running: st.State == svc.Running, PID: st.ProcessId}, nil
}

func Start(name string) error {
	m, s, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()
	return s.Start()
}

// Stop — xizmatni to'xtatadi va to'xtaguncha (ko'pi bilan timeout) kutadi.
func Stop(name string, timeout time.Duration) error {
	m, s, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()

	st, err := s.Control(svc.Stop)
	if err != nil {
		// Allaqachon to'xtagan bo'lsa — xato emas
		if q, qerr := s.Query(); qerr == nil && q.State == svc.Stopped {
			return nil
		}
		return err
	}
	deadline := time.Now().Add(timeout)
	for st.State != svc.Stopped {
		if time.Now().After(deadline) {
			return fmt.Errorf("%s %s ichida to'xtamadi", name, timeout)
		}
		time.Sleep(300 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return err
		}
	}
	return nil
}

func Restart(name string) error {
	if err := Stop(name, 20*time.Second); err != nil {
		return err
	}
	return Start(name)
}
