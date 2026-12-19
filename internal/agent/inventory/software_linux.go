package inventory

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// collectSoftware — Debian/Ubuntu: dpkg-query, RHEL/Fedora: rpm.
func collectSoftware(ctx context.Context) ([]Software, error) {
	if _, err := exec.LookPath("dpkg-query"); err == nil {
		return queryPackages(ctx, "dpkg-query", "-W", "-f=${Package}\t${Version}\t${Maintainer}\n")
	}
	if _, err := exec.LookPath("rpm"); err == nil {
		return queryPackages(ctx, "rpm", "-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\t%{VENDOR}\n")
	}
	return nil, errors.New("dpkg ham, rpm ham topilmadi")
}

func collectUserSoftware(context.Context) ([]Software, error) { return nil, nil }

func queryPackages(ctx context.Context, name string, args ...string) ([]Software, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil, err
	}
	var list []Software
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) == 3 {
			list = append(list, Software{Name: parts[0], Version: parts[1], Publisher: parts[2]})
		}
	}
	return list, nil
}
