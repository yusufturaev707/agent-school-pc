// agent — Collector xizmati, Helper va o'rnatish/o'chirish buyruqlari bitta binary'da.
//
//	agent service                         Collector (Windows Service / systemd / launchd ishga tushiradi)
//	agent --helper                        Helper (Guardian foydalanuvchi sessiyasida ishga tushiradi)
//	agent enroll --server URL --token T   kompyuterni maktabga biriktirish (installer chaqiradi)
//	agent uninstall [--code KOD]          boshqariladigan o'chirish (admin + server ruxsat kodi)
//	agent inventory                       hardware va dasturlar ro'yxatini ko'rsatish (tekshirish uchun)
//	agent version
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/collector"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/enroll"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/helper"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/logging"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/uninstall"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	paths := platform.Get()

	var err error
	switch os.Args[1] {
	case "service":
		err = runService(paths)
	case "--helper", "helper":
		err = runHelper(os.Args[2:])
	case "enroll":
		err = runEnroll(paths, os.Args[2:])
	case "uninstall":
		err = runUninstall(paths, os.Args[2:])
	case "inventory":
		err = printInventory()
	case "version":
		fmt.Println(version.Version, version.Platform())
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "foydalanish: agent service | --helper | enroll | uninstall | inventory | version")
}

func runService(paths platform.Paths) error {
	level := new(slog.LevelVar)
	records := make(chan logging.Record, 100)
	log, closer := logging.New(logging.Options{
		Dir: paths.LogDir, FileName: "collector.log", Level: level,
		Stderr: os.Getenv("SCHOOLAGENT_HOME") != "", // dev rejimida konsolga ham
		Forward: func(r logging.Record) {
			select { // ERROR loglar serverga; navbat to'lsa — tashlab yuboramiz (bloklamaymiz)
			case records <- r:
			default:
			}
		},
	})
	defer closer.Close()

	c := &collector.Collector{Paths: paths, Log: log, LogLevel: level, LogRecords: records}
	err := svcrun.Run(platform.CollectorService, c.Run)
	if err != nil {
		log.Error("collector xato bilan to'xtadi", "err", err)
	}
	return err
}

func runHelper(args []string) error {
	fs := flag.NewFlagSet("helper", flag.ExitOnError)
	debug := fs.Bool("debug", false, "loglarni konsolga chiqarish")
	_ = fs.Parse(args)

	if ok, _ := helper.AcquireSessionLock(); !ok {
		os.Exit(helper.ExitAlreadyRunning)
	}

	// Helper oddiy foydalanuvchi huquqida: umumiy log papkasiga yoza olmaydi (ataylab).
	out := io.Discard
	if *debug {
		out = os.Stderr
	}
	log := slog.New(slog.NewJSONHandler(out, nil))

	// Logoff / kompyuter o'chishi: Windows CTRL_LOGOFF/CTRL_SHUTDOWN -> SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	return (&helper.Helper{Log: log}).Run(ctx)
}

func runEnroll(paths platform.Paths, args []string) error {
	fs := flag.NewFlagSet("enroll", flag.ExitOnError)
	server := fs.String("server", "", "API manzili, masalan https://api.example.uz")
	token := fs.String("token", os.Getenv("SCHOOL_AGENT_ENROLL_TOKEN"), "enrollment token")
	school := fs.Int("school-id", 0, "maktab ID (ommaviy o'rnatish uchun; berilmasa — interaktiv tanlov)")
	_ = fs.Parse(args)
	if *server == "" || *token == "" {
		return fmt.Errorf("--server va --token majburiy")
	}
	return enroll.Run(context.Background(), paths, enroll.Options{
		ServerURL: *server, Token: *token, SchoolID: *school, In: os.Stdin, Out: os.Stdout,
	})
}

func runUninstall(paths platform.Paths, args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	code := fs.String("code", os.Getenv("SCHOOL_AGENT_UNINSTALL_CODE"), "server bergan ruxsat kodi")
	_ = fs.Parse(args)
	return uninstall.Run(context.Background(), paths, *code, os.Stdin, os.Stdout)
}

func printInventory() error {
	ctx := context.Background()
	hw, hwErr := inventory.CollectHardware(ctx)
	sw, swErr := inventory.CollectSoftware(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{"hardware": hw, "software_count": len(inventory.Normalize(sw)), "os": platform.OSVersion()})
	if hwErr != nil {
		fmt.Fprintln(os.Stderr, "hardware ogohlantirish:", hwErr)
	}
	return swErr
}
