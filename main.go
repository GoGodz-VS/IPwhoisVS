// ipwhois — легковесный сервис определения IP-адреса и геолокации посетителя.
//
// Один статический бинарник: фронтенд встроен через embed, базы GeoIP —
// локальные файлы .mmdb (DB-IP Lite, формат MaxMind). Никаких фреймворков:
// только stdlib net/http и oschwald/maxminddb-golang (pure Go, без CGO).
//
// Сервис слушает ТОЛЬКО 127.0.0.1 — наружу трафик отдаёт реверс-прокси
// (Caddy/nginx), поэтому реальный IP клиента приходит в X-Forwarded-For.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/GoGodz-VS/IPwhoisVS/internal/asnrange"
	"github.com/GoGodz-VS/IPwhoisVS/internal/extapi"
	"github.com/GoGodz-VS/IPwhoisVS/internal/geoip"
	"github.com/GoGodz-VS/IPwhoisVS/internal/rdns"
	"github.com/GoGodz-VS/IPwhoisVS/internal/server"
)

// web — фронтенд целиком (HTML, CSS, JS, шрифт) вшивается в бинарник:
// на сервере не нужно таскать отдельные файлы статики.
//
//go:embed web
var webFS embed.FS

// version — версия сборки. Подставляется при компиляции:
//
//	go build -ldflags "-X main.version=v1.2.0"
//
// Локальные сборки без ldflags показывают "dev". Видна в `-version`,
// журнале старта и ответе /healthz.
var version = "dev"

const (
	defaultAddr = "127.0.0.1:8077"
	defaultData = "data"
	// Как часто проверять, не подменили ли файл базы на диске
	// (update-geoip.sh меняет его раз в месяц). Без рестарта сервиса.
	dbReloadInterval = 15 * time.Minute
)

func main() {
	// --- Флаги командной строки (дублируются переменными окружения IPWHOIS_*) ---
	addr := flag.String("addr", envOr("IPWHOIS_ADDR", defaultAddr),
		"адрес прослушивания; только loopback, наружу отдаёт Caddy")
	dataDir := flag.String("data", envOr("IPWHOIS_DATA", defaultData),
		"каталог с базами .mmdb")
	logIP := flag.Bool("log-ip", envOr("IPWHOIS_LOG_IP", "") == "1",
		"писать IP клиента в журнал (по умолчанию ВЫКЛ — приватность посетителей)")
	trustedProxies := flag.String("trusted-proxies", envOr("IPWHOIS_TRUSTED_PROXIES", "127.0.0.0/8,::1/128"),
		"список CIDR прокси, которым доверяем X-Forwarded-For")
	// Внешние запросы сервера: обратный DNS и RIPEstat. Оба с таймаутами
	// и кэшем; отключаются для полностью оффлайн-режима.
	rdnsOn := flag.Bool("rdns", envBool("IPWHOIS_RDNS", true),
		"обратный DNS (PTR) для IP клиента (таймаут 2с, кэш 10 мин)")
	asnRangesOn := flag.Bool("asn-ranges", envBool("IPWHOIS_ASN_RANGES", true),
		"диапазоны AS через RIPEstat (таймаут 5с, кэш 24ч)")
	showVersion := flag.Bool("version", false, "показать версию и выйти")
	flag.Parse()

	if *showVersion {
		fmt.Println("ipwhois", version)
		return
	}

	// --- Журнал: stdout уходит в journald (systemd) ---
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	// --- Доверенные прокси: из них разрешено верить X-Forwarded-For ---
	trusted, err := parseCIDRs(*trustedProxies)
	if err != nil {
		slog.Error("неверный список доверенных прокси", "err", err)
		os.Exit(1)
	}

	// --- GeoIP: обе базы; отсутствие файла — не фатально, IP всё равно отдадим ---
	g, err := geoip.Open(*dataDir)
	if err != nil {
		slog.Error("не удалось открыть базы GeoIP", "err", err)
		os.Exit(1)
	}
	defer g.Close()

	// Фоновый наблюдатель: подхватывает свежую базу по mtime без рестарта.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g.Watch(ctx, dbReloadInterval)

	// --- Опциональный клиент внешних API (выключен, если IPWHOIS_EXTERNAL_URL пуст) ---
	ext := extapi.NewFromEnv()

	// --- PTR-резолвер и клиент RIPEstat (nil = выключено) ---
	var resolver *rdns.Resolver
	var asnClient *asnrange.Client
	if *rdnsOn {
		resolver = rdns.New(nil)
	}
	if *asnRangesOn {
		asnClient = asnrange.New()
	}

	// --- HTTP-сервер ---
	srv := &http.Server{
		Addr:    *addr,
		Handler: server.New(server.Config{
			Geo:     g,
			Trusted: trusted,
			Ext:     ext,
			RDNS:    resolver,
			ASN:     asnClient,
			LogIP:   *logIP,
			Web:     webFS,
			Version: version,
		}),
		// Жёсткие таймауты: сервис отдаёт только GET-ответы, тел запросов не читает.
		ReadHeaderTimeout: 10 * time.Second, // защита от slowloris
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10, // 16 КБ хватит за глаза
	}

	go func() {
		slog.Info("старт", "version", version, "addr", *addr, "data", *dataDir,
			"city", g.Status(geoip.CityDB), "asn", g.Status(geoip.ASNDB),
			"external_api", ext.Describe())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	// --- Graceful shutdown по SIGINT/SIGTERM (systemd шлёт SIGTERM) ---
	<-ctx.Done()
	slog.Info("сигнал завершения, останавливаюсь")
	shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shCtx); err != nil {
		slog.Error("shutdown", "err", err)
	}
}

// envOr возвращает значение переменной окружения или запасной вариант.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// envBool читает булеву переменную окружения ("0"/"false" = false).
func envBool(key string, fallback bool) bool {
	switch strings.ToLower(os.Getenv(key)) {
	case "0", "false", "no", "off":
		return false
	case "1", "true", "yes", "on":
		return true
	}
	return fallback
}

// parseCIDRs разбирает "127.0.0.0/8,::1/128" в []*net.IPNet.
func parseCIDRs(list string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			// Один адрес без маски — считаем /32 или /128.
			if strings.Contains(part, ":") {
				part += "/128"
			} else {
				part += "/32"
			}
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", part, err)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("пустой список")
	}
	return out, nil
}
