package svcctl

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func unit(name string) string { return name + ".service" }

func Query(name string) (Status, error) {
	out, err := exec.Command("systemctl", "show", unit(name), "-p", "ActiveState", "-p", "MainPID").Output()
	if err != nil {
		return Status{}, err
	}
	var st Status
	for _, line := range strings.Split(string(out), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "ActiveState":
			st.Running = v == "active"
		case "MainPID":
			pid, _ := strconv.ParseUint(v, 10, 32)
			st.PID = uint32(pid)
		}
	}
	return st, nil
}

func Start(name string) error { return exec.Command("systemctl", "start", unit(name)).Run() }

func Stop(name string, _ time.Duration) error {
	return exec.Command("systemctl", "stop", unit(name)).Run()
}

func Restart(name string) error { return exec.Command("systemctl", "restart", unit(name)).Run() }
