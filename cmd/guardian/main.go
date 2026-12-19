// guardian — kichik yuqori huquqli xizmat (watchdog, update, himoya).
//
//	guardian service                  xizmat sifatida ishlash (SCM / systemd / launchd)
//	guardian install [--version X]    xizmatlarni o'rnatish va ishga tushirish (installer chaqiradi)
//	guardian protect                  ACL/DACL himoyasini qo'lda qayta qo'llash
//	guardian version
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/guardian"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/install"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/logging"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "foydalanish: guardian service | install | protect | version")
		os.Exit(2)
	}
	paths := platform.Get()

	var err error
	switch os.Args[1] {
	case "service":
		err = runService(paths)
	case "install":
		fs := flag.NewFlagSet("install", flag.ExitOnError)
		v := fs.String("version", version.Version, "o'rnatilgan agent versiyasi (versions/<v>/)")
		_ = fs.Parse(os.Args[2:])
		if err = install.Install(paths, *v); err == nil {
			fmt.Println("Xizmatlar o'rnatildi va ishga tushirildi.")
		}
	case "protect":
		err = install.ApplyProtection(paths)
	case "version":
		fmt.Println(version.Version, version.Platform())
	default:
		fmt.Fprintln(os.Stderr, "noma'lum buyruq:", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		os.Exit(1)
	}
}

func runService(paths platform.Paths) error {
	level := new(slog.LevelVar)
	log, closer := logging.New(logging.Options{
		Dir: paths.LogDir, FileName: "guardian.log", Level: level,
		Stderr: os.Getenv("SCHOOLAGENT_HOME") != "",
	})
	defer closer.Close()

	g := &guardian.Guardian{Paths: paths, Log: log, Protect: install.ApplyProtection}
	err := svcrun.Run(platform.GuardianService, g.Run)
	if err != nil {
		log.Error("guardian xato bilan to'xtadi", "err", err)
	}
	return err
}
