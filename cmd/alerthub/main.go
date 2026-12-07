// alerthub — повітряні тривоги ukrainealarm в одній службі.
//
// Збирач (internal/collector) приймає підписані webhook, щохвилини звіряється з API
// ukrainealarm і пише стан і журнал у SQLite. Роздача (internal/cast) у тому ж процесі
// й тій самій БД віддає стан пристроям за токенами: API, сумісність з v3, адмінка.
// Роздача читає збирача через слухач у пам'яті, без мережі й окремого порту.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/Hyrol7/ukrainealarm-hub/internal/cast"
	"github.com/Hyrol7/ukrainealarm-hub/internal/collector"
)

// version задається при збірці: -ldflags "-X main.version=1.0.0"
var version = "dev"

const usageText = `alerthub %s — повітряні тривоги ukrainealarm: прийом, БД і API для пристроїв

  alerthub run              запустити службу (так її запускає systemd)
  alerthub check            перевірити все: ключ підпису, API, публічну адресу, роздачу
  alerthub subscribe        підписати PUBLIC_HOOK_URL на webhook ukrainealarm
  alerthub update           змінити адресу webhook на PUBLIC_HOOK_URL
  alerthub unsubscribe      відписатися
  alerthub token …          токени пристроїв (alerthub token — довідка)
  alerthub admin …          вхід в адмінку: пароль і 2FA
  alerthub testregion …     тестова область: вигадані тривоги для перевірок
  alerthub verify           звірити роздачу з живим ukrainealarm (1 запит до API)
  alerthub import …         перенести дані з SQLite-баз alertd і alertcast (alerthub import -h)
  alerthub version

Налаштування — змінні середовища (/etc/alerthub/alerthub.env).
`

// Типові значення однієї служби; змінна середовища чи рядок у alerthub.env мають перевагу.
var defaults = map[string]string{
	"ADMIN_SOCKET": "/run/alerthub/admin.sock",
	"LOCAL_LISTEN": "127.0.0.1:8792",
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	cmd := "run"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd != "run" && cmd != "version" {
		if err := cast.LoadEnvFile(envOr("ENV_FILE", "/etc/alerthub/alerthub.env")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "попередження:", err)
		}
	}
	// Окремий alertd (ALERTD_URL) — лише роздача, як колишній alertcast: для тестів і діагностики.
	split := os.Getenv("ALERTD_URL") != ""
	for k, v := range defaults {
		if _, ok := os.LookupEnv(k); !ok {
			os.Setenv(k, v)
		}
	}
	collector.SetVersion(version)
	cast.SetVersion(version)
	ccfg, kcfg := configs(split)

	switch cmd {
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		err := run(ctx, ccfg, kcfg, split)
		stop()
		if err != nil {
			log.Fatal(err)
		}
	case "subscribe", "update", "unsubscribe":
		os.Exit(webhookCmd(ccfg, kcfg, cmd, split))
	case "check":
		code := 0
		if !split {
			fmt.Println("== збирач (webhook, API ukrainealarm)")
			code = collector.Check(ccfg)
			fmt.Println("\n== роздача (API для пристроїв)")
		}
		if c := cast.Check(kcfg); c != 0 {
			code = c
		}
		os.Exit(code)
	case "token":
		os.Exit(cast.TokenCmd(kcfg, os.Args[2:]))
	case "testregion":
		os.Exit(cast.TestRegionCmd(kcfg, os.Args[2:]))
	case "admin":
		os.Exit(cast.AdminCmd(kcfg, os.Args[2:], os.Stdin, os.Stdout))
	case "verify":
		os.Exit(cast.Verify(kcfg))
	case "import":
		os.Exit(importCmd(kcfg.DSN, os.Args[2:]))
	case "version", "-v", "--version":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, usageText, version)
		os.Exit(2)
	}
}

// configs — налаштування обох частин з одного набору змінних. LOCAL_LISTEN — це /health і /stats
// служби; локальний API збирача доступний там же під /collector/ (лише loopback).
func configs(split bool) (collector.Config, cast.Config) {
	ccfg := collector.LoadConfig()
	kcfg := cast.LoadConfig()
	local := kcfg.LocalListen
	ccfg.LocalListen = local + "/collector" // для check: http://<LOCAL_LISTEN>/collector/stats
	ccfg.DSN, ccfg.SiteTitle = kcfg.DSN, kcfg.SiteTitle
	if !split {
		kcfg.AlertdURL = "http://" + local + "/collector" // CLI (check, verify) іде через loopback-порт служби
	}
	return ccfg, kcfg
}

func run(ctx context.Context, ccfg collector.Config, kcfg cast.Config, split bool) error {
	if split {
		return cast.Run(ctx, kcfg, cast.Options{})
	}
	if err := cast.Validate(kcfg); err != nil { // помилку в налаштуваннях видно до старту збирача
		return err
	}
	mem := newMemListener()
	var webhook atomic.Pointer[collector.WebhookFunc]
	ready := make(chan http.Handler, 1)
	cctx, cstop := context.WithCancel(ctx)
	defer cstop()
	cdone := make(chan error, 1)
	go func() {
		cdone <- collector.Run(cctx, ccfg, collector.Options{LocalLn: mem, Supervised: true,
			Ready:   func(h http.Handler) { ready <- h },
			Webhook: func(f collector.WebhookFunc) { webhook.Store(&f) }})
	}()
	var h http.Handler
	select {
	case h = <-ready:
	case err := <-cdone:
		return fmt.Errorf("збирач: %w", err)
	}
	kcfg.AlertdURL = "http://localhost" // ім'я для журналу: з'єднання йдуть через слухач у пам'яті
	err := cast.Run(ctx, kcfg, cast.Options{AlertdDial: mem.Dial, Collector: h,
		Webhook: func(ctx context.Context, cmd, url string) (string, error) {
			f := webhook.Load()
			if f == nil {
				return "", errors.New("збирач ще не запущений")
			}
			return (*f)(ctx, cmd, url)
		}})
	cstop()
	mem.Close()
	if cerr := <-cdone; err == nil && cerr != nil {
		err = fmt.Errorf("збирач: %w", cerr)
	}
	return err
}

// webhookCmd — через запущену службу, у її черзі запитів до API; якщо служба не працює — напряму.
func webhookCmd(ccfg collector.Config, kcfg cast.Config, cmd string, split bool) int {
	if !split {
		if err := collector.CheckHookURL(ccfg); err != nil {
			fmt.Fprintln(os.Stderr, "помилка:", err)
			return 1
		}
		fmt.Println("через службу alerthub (чекає свого місця в черзі запитів до API, до хвилини)…")
		msg, reached, err := cast.WebhookViaService(kcfg, cmd, ccfg.PublicURL)
		if reached {
			if err != nil {
				fmt.Fprintln(os.Stderr, "помилка:", err)
				return 1
			}
			fmt.Printf("%s: OK %s\n", cmd, msg)
			return 0
		}
		fmt.Println("служба не запущена — запит напряму")
	}
	collector.WebhookCmd(ccfg, cmd)
	return 0
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
