// school-server — maktab kompyuterlari nazorat tizimining backend'i (bitta binary).
//
//	school-server serve   [-config /etc/school-server/config.yaml]   HTTP + WebSocket server
//	school-server migrate [-config ...]                              DB migratsiyalari
//	school-server seed    [-config ...] -admin-password P [-schools-csv F]   boshlang'ich ma'lumotlar
//	school-server keygen  -out /etc/school-server/command.key       buyruqlarni imzolash kaliti
//	school-server version
//
// Bitta jarayon: REST API (/api/...), agentlar WebSocket'i (/ws/agent), admin panel
// WebSocket'i (/ws/dashboard), hodisalarni paketlab yozish va holat kuzatuvi.
// Tashqariga nginx chiqaradi (TLS, statik admin panel, rate limit).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // serverda tzdata o'rnatilmagan bo'lsa ham Asia/Tashkent ishlaydi

	"github.com/redis/go-redis/v9"

	"github.com/yusufturaev707/agent-school-pc/internal/server/api"
	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/commands"
	"github.com/yusufturaev707/agent-school-pc/internal/server/config"
	"github.com/yusufturaev707/agent-school-pc/internal/server/hwprofile"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ingest"
	"github.com/yusufturaev707/agent-school-pc/internal/server/presence"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ws"
)

// version — build paytida: -ldflags "-X main.version=1.0.0"
var version = "dev"

const defaultConfig = "/etc/school-server/config.yaml"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "migrate":
		err = migrate(args)
	case "seed":
		err = seed(args)
	case "import-schools":
		err = importSchools(args)
	case "keygen":
		err = keygen(args)
	case "version":
		fmt.Println(version)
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
	fmt.Fprintln(os.Stderr, `foydalanish: school-server <buyruq> [parametrlar]

  serve     HTTP + WebSocket serverni ishga tushiradi
  migrate   DB migratsiyalarini bajaradi
  seed      viloyatlar, tuman/maktablar va admin foydalanuvchini yaratadi
  import-schools  mavjud bazaga tuman va maktablarni CSV'dan qo'shadi (-csv)
  keygen    buyruqlarni imzolash kalitini (command.key) yaratadi
  version   versiyani ko'rsatadi

Har buyruq uchun: school-server <buyruq> -h`)
}

func loadConfig(fs *flag.FlagSet, args []string) (config.Config, error) {
	path := fs.String("config", envOr("SCHOOL_CONFIG", defaultConfig), "YAML sozlamalar fayli")
	if err := fs.Parse(args); err != nil {
		return config.Config{}, err
	}
	return config.Load(*path)
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

// ---------------------------------------------------------------- serve

func serve(args []string) error {
	cfg, err := loadConfig(flag.NewFlagSet("serve", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)

	// SIGTERM (systemctl stop/restart) yoki Ctrl+C — graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Bajarilmagan migratsiyalar ishga tushishda avtomatik qo'llanadi — kod yangilanib, baza
	// eski qolsa ("column ... does not exist") server ishlamay qolmasin. Bajarilganlari qayta
	// ishlamaydi; advisory lock tufayli bir nechta nusxa bir vaqtda ishga tushsa ham xavfsiz.
	if err := store.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migratsiya: %w", err)
	}

	pool, err := store.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Uskuna profillari (filtrlar uchun): yangi migratsiyadan yoki hisoblash qoidasi o'zgargandan
	// keyin — fonda, server ishini kutdirmasdan.
	go func() {
		if err := hwprofile.Backfill(ctx, pool, log); err != nil && ctx.Err() == nil {
			log.Warn("uskuna profillarini hisoblab bo'lmadi", "err", err)
		}
	}()

	ropts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("redis_url: %w", err)
	}
	rdb := redis.NewClient(ropts)
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("Redis'ga ulanib bo'lmadi: %w", err)
	}

	signer, err := auth.LoadSigner(cfg.CommandKeyFile)
	if err != nil {
		return err
	}
	jwt := auth.JWT{Secret: []byte(cfg.JWTSecret), TTL: cfg.JWTTTL}

	tracker := presence.New(rdb, pool, cfg.AliveTTL, log.With("comp", "presence"))
	writer := ingest.NewWriter(pool, rdb, cfg.BatchSize, cfg.BatchInterval, log.With("comp", "ingest"))
	bus := commands.NewBus(rdb, log.With("comp", "commands"))
	agents := &ws.AgentHandler{
		Pool: pool, Presence: tracker, Writer: writer, Commands: bus,
		Conns: ws.NewManager(), Log: log.With("comp", "ws-agent"),
	}
	dashboard := &ws.DashboardHub{Pool: pool, RDB: rdb, JWT: jwt, Log: log.With("comp", "ws-dashboard")}
	rest := &api.Server{
		Pool: pool, Presence: tracker, Commands: bus, Signer: signer, JWT: jwt,
		EnrollToken: cfg.EnrollToken, HeartbeatInterval: cfg.HeartbeatInterval, AliveTTL: cfg.AliveTTL,
		UninstallCodeTTL: cfg.UninstallCodeTTL, Log: log.With("comp", "api"),
	}

	mux := http.NewServeMux()
	rest.Register(mux)
	mux.Handle("GET /ws/agent", agents)
	mux.Handle("GET /ws/dashboard", dashboard)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// WriteTimeout yo'q: WebSocket ulanishlari soatlab ochiq turadi
	}

	// Fon ishlari alohida kontekstda: ular HTTP'dan KEYIN to'xtatiladi (navbatdagi hodisalar yozib olinsin)
	workCtx, stopWork := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Go(func() { tracker.Run(workCtx) })
	workers.Go(func() { writer.Run(workCtx) })
	workers.Go(func() { dashboard.Run(workCtx) })
	workers.Go(func() { bus.Listen(workCtx, agents.OnCommandSignal) })

	serveErr := make(chan error, 1)
	go func() {
		log.Info("server ishga tushdi", "listen", cfg.Listen, "version", version)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		stopWork()
		workers.Wait()
		return err
	case <-ctx.Done():
	}

	// ---------------- graceful shutdown
	log.Info("to'xtatilmoqda...", "agents", agents.Conns.Count())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx) // yangi ulanishlar qabul qilinmaydi, REST so'rovlari tugaydi
	dashboard.Shutdown()
	agents.Shutdown(15 * time.Second) // agentlar 1001 bilan uziladi va qayta ulanadi
	stopWork()                        // writer navbatdagilarni, presence oxirgi holatlarni yozadi
	workers.Wait()
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("to'xtadi")
	return nil
}

// ---------------------------------------------------------------- migrate

func migrate(args []string) error {
	cfg, err := loadConfig(flag.NewFlagSet("migrate", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := store.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}
	fmt.Println("Migratsiyalar bajarildi.")
	return nil
}

// ---------------------------------------------------------------- keygen

func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	out := fs.String("out", "command.key", "shaxsiy kalit fayli (MAXFIY, faqat serverda)")
	_ = fs.Parse(args)

	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("%s allaqachon mavjud — ustidan yozilmaydi (agentlar eski kalitga ishonadi)", *out)
	}
	privPEM, pub, err := auth.GenerateKeyPEM()
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, privPEM, 0o600); err != nil {
		return err
	}
	fmt.Printf("Yaratildi: %s (ruxsat 0600)\nPublic key (agentlar enrollment paytida avtomatik oladi):\n%s\n", *out, pub)
	return nil
}
