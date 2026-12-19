package svcctl

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func target(label string) string { return "system/" + label }

func Query(label string) (Status, error) {
	out, err := exec.Command("launchctl", "print", target(label)).Output()
	if err != nil {
		return Status{}, err
	}
	var st Status
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "pid = "); ok {
			pid, _ := strconv.ParseUint(v, 10, 32)
			st.PID = uint32(pid)
			st.Running = pid > 0
		}
	}
	return st, nil
}

func Start(label string) error { return exec.Command("launchctl", "kickstart", target(label)).Run() }

func Stop(label string, _ time.Duration) error {
	return exec.Command("launchctl", "kill", "SIGTERM", target(label)).Run()
}

func Restart(label string) error {
	return exec.Command("launchctl", "kickstart", "-k", target(label)).Run()
}
