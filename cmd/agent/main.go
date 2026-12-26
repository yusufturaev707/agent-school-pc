// agent — Collector xizmati, Helper va o'rnatish/o'chirish buyruqlari bitta binary'da.
//
//	agent service                         Collector (Windows Service / systemd / launchd ishga tushiradi)
//	agent --helper                        Helper (Guardian foydalanuvchi sessiyasida ishga tushiradi)
//	agent enroll --server URL --token T   kompyuterni maktabga biriktirish (installer chaqiradi)
//	agent enroll-list --server URL ...    viloyat/tuman/maktab ro'yxati (installer oynasidagi tanlov uchun)
//	agent uninstall [--code KOD]          boshqariladigan o'chirish (admin + server ruxsat kodi)
//	agent prepare-upgrade                 ustidan o'rnatishdan oldin xizmatlarni to'xtatish (installer chaqiradi)
//	agent inventory                       hardware va dasturlar ro'yxatini ko'rsatish (tekshirish uchun)
//	agent version
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/collector"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/enroll"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/helper"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/install"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/inventory"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/logging"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcrun"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/uninstall"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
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
		err = runHelper(paths, os.Args[2:])
	case "enroll":
		err = runEnroll(paths, os.Args[2:])
	case "enroll-list":
		err = runEnrollList(os.Args[2:])
	case "uninstall":
		err = runUninstall(paths, os.Args[2:])
	case "prepare-upgrade":
		// Installer ustidan o'rnatishdan oldin chaqiradi (xizmatlar va Helper'lar to'xtatiladi)
		err = install.PrepareUpgrade(paths)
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

func runHelper(paths platform.Paths, args []string) error {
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

	// Logoff / kompyuter o'chishi: Linux/macOS'da SIGTERM keladi, Windows'da esa WM_ENDSESSION
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	finished := make(chan struct{})
	helper.WatchSessionEnd(stop, finished, log)
	defer close(finished)
	return (&helper.Helper{Log: log, Outdated: helperOutdated(paths)}).Run(ctx)
}

// helperOutdated — Windows'da Guardian yangilanishdan keyin eski versiyadagi Helper'ni
// o'ldirmaydi (o'ldirilsa Collector buni "helper_killed" deb yozardi va eski agent.exe
// band bo'lib, uni tozalab bo'lmasdi). Helper o'zi sezib chiqadi; Guardian <= 10 s ichida
// joriy versiyani ishga tushiradi. Linux/macOS'da Helper'ni OS "current" symlink orqali
// ishga tushiradi va u qayta ishga tushirilmaydi — u yerda tekshirilmaydi.
func helperOutdated(paths platform.Paths) func() bool {
	if runtime.GOOS != "windows" {
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return nil
	}
	return func() bool {
		st, err := (&update.Installer{Paths: paths}).LoadState()
		if err != nil || st.Current == "" {
			return false
		}
		want := filepath.Join(paths.VersionsDir(), st.Current, platform.AgentBinary)
		if strings.EqualFold(filepath.Clean(want), filepath.Clean(self)) {
			return false
		}
		// Faqat versions\ ichidan (Guardian) ishga tushirilgan nusxa; qo'lda ishga tushirilgani emas
		if rel, err := filepath.Rel(paths.VersionsDir(), self); err != nil || strings.HasPrefix(rel, "..") {
			return false
		}
		_, err = os.Stat(want)
		return err == nil
	}
}

func runEnroll(paths platform.Paths, args []string) error {
	fs := flag.NewFlagSet("enroll", flag.ExitOnError)
	server := fs.String("server", "", "API manzili, masalan https://api.example.uz")
	token := fs.String("token", os.Getenv("SCHOOL_AGENT_ENROLL_TOKEN"), "enrollment token")
	school := fs.Int("school-id", 0, "maktab ID (ommaviy o'rnatish uchun; berilmasa — interaktiv tanlov)")
	result := fs.String("result", "", "xato sababi yoziladigan fayl (installer oynasi uchun)")
	_ = fs.Parse(args)
	if *server == "" || *token == "" {
		return fmt.Errorf("--server va --token majburiy")
	}
	err := enroll.Run(context.Background(), paths, enroll.Options{
		ServerURL: *server, Token: *token, SchoolID: *school, In: os.Stdin, Out: os.Stdout,
	})
	if *result != "" {
		return errors.Join(err, enroll.WriteResult(*result, nil, err))
	}
	return err
}

// runEnrollList — installer oynasidagi ro'yxatlar: --region ham, --district ham berilmasa — viloyatlar.
func runEnrollList(args []string) error {
	fs := flag.NewFlagSet("enroll-list", flag.ExitOnError)
	server := fs.String("server", "", "API manzili")
	token := fs.String("token", os.Getenv("SCHOOL_AGENT_ENROLL_TOKEN"), "enrollment token")
	region := fs.Int("region", 0, "shu viloyatning tumanlari")
	district := fs.Int("district", 0, "shu tumanning maktablari")
	result := fs.String("result", "", "javob yoziladigan fayl")
	_ = fs.Parse(args)
	if *server == "" || *token == "" || *result == "" {
		return fmt.Errorf("--server, --token va --result majburiy")
	}
	places, err := enroll.List(context.Background(), *server, *token, *region, *district)
	return errors.Join(err, enroll.WriteResult(*result, places, err))
}

func runUninstall(paths platform.Paths, args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	code := fs.String("code", os.Getenv("SCHOOL_AGENT_UNINSTALL_CODE"), "server bergan ruxsat kodi")
	_ = fs.Parse(args)
	err := uninstall.Run(context.Background(), paths, *code, os.Stdin, os.Stdout)
	if err != nil && *code == "" {
		// Kod konsolda so'ralgan (installer oynasi): oyna yopilib ketmasin — sababi ko'rinsin
		fmt.Fprintln(os.Stderr, "XATO:", err)
		fmt.Fprint(os.Stderr, "Oynani yopish uchun Enter bosing...")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
	return err
}

func printInventory() error {
	ctx := context.Background()
	hw, hwErr := inventory.CollectHardware(ctx)
	sw, swErr := inventory.CollectSoftware(ctx)
	periph, pErr := inventory.CollectPeripherals(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"hardware": hw, "peripherals": periph, "software_count": len(inventory.Normalize(sw)), "os": platform.OSVersion(),
	})
	if hwErr != nil {
		fmt.Fprintln(os.Stderr, "hardware ogohlantirish:", hwErr)
	}
	if pErr != nil {
		fmt.Fprintln(os.Stderr, "tashqi qurilmalar ogohlantirish:", pErr)
	}
	return swErr
}
