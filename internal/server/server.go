// Package server — HTTP-хендлеры и middleware.
//
// Маршруты:
//
//	GET /            — HTML-страница (из embed, файл передаётся через Config.Web)
//	GET /static/...  — CSS/JS/шрифт (из embed, кэш на сутки)
//	GET /ip          — только IP, text/plain (для curl-скриптов)
//	GET /api/v1/info — полный JSON: IP, гео, ASN, UA, заголовки
//	GET /healthz     — для проверок живости
//	GET /robots.txt  — полное запрещение индексации
//
// Каждый ответ снабжается X-Robots-Tag: noindex и жёсткой CSP — сайт
// приватный, никаких внешних ресурсов со страницы не грузится.
package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GoGodz-VS/IPwhoisVS/internal/asnrange"
	"github.com/GoGodz-VS/IPwhoisVS/internal/extapi"
	"github.com/GoGodz-VS/IPwhoisVS/internal/geoip"
	"github.com/GoGodz-VS/IPwhoisVS/internal/iputil"
	"github.com/GoGodz-VS/IPwhoisVS/internal/rdns"
	"github.com/GoGodz-VS/IPwhoisVS/internal/ua"
)

// Config — зависимости сервера. Web — встроенное дерево фронтенда
// (embed.FS из main.go: web/index.html + web/static/...).
// RDNS и ASN включаются не-nil значениями; nil — функция выключена.
type Config struct {
	Geo     *geoip.Geo
	Trusted []*net.IPNet     // CIDR прокси, которым верим X-Forwarded-For
	Ext     *extapi.Client   // опциональный обогатитель (по умолчанию выключен)
	RDNS    *rdns.Resolver   // обратный DNS (PTR) — включён по умолчанию
	ASN     *asnrange.Client // диапазоны AS через RIPEstat — включён по умолчанию
	LogIP   bool             // писать IP клиента в журнал (по умолчанию нет — приватность)
	Web     fs.FS
	Version string // версия сборки: видна в /healthz (подставляется ldflags)

	// asnTemplate — содержимое web/asn.html, заполняется в New().
	asnTemplate string
}

// New собирает полный http.Handler со всеми middleware.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()

	// --- Фронтенд из embed: страницы читаются один раз на старте ---
	indexHTML, err := fs.ReadFile(cfg.Web, "web/index.html")
	if err != nil {
		// Отсутствие встроенной страницы — ошибка сборки, а не рантайма.
		panic("server: web/index.html не найден в embed: " + err.Error())
	}
	asnHTML, err := fs.ReadFile(cfg.Web, "web/asn.html")
	if err != nil {
		panic("server: web/asn.html не найден в embed: " + err.Error())
	}
	cfg.asnTemplate = string(asnHTML)
	staticFS, err := fs.Sub(cfg.Web, "web/static")
	if err != nil {
		panic("server: web/static не найден в embed: " + err.Error())
	}

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		serveStatic(staticFS, strings.TrimPrefix(r.URL.Path, "/static/"), w, r)
	})
	mux.HandleFunc("GET /ip", cfg.handleIP)
	mux.HandleFunc("GET /api/v1/info", cfg.handleInfo)
	mux.HandleFunc("GET /asn/{asn}", cfg.handleASNPage)
	mux.HandleFunc("GET /healthz", cfg.handleHealth)
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
	})

	// Порядок: recover → лог → security-заголовки → роутер.
	return recoverMiddleware(logMiddleware(cfg, securityHeaders(mux)))
}

// --- хендлеры ---

// handleIP — голый IP текстом: `curl <host>/ip`.
func (c Config) handleIP(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := iputil.ClientIP(r, c.Trusted)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(ip.String() + "\n"))
}

// infoResponse — структура JSON-ответа /api/v1/info.
type infoResponse struct {
	IP         string              `json:"ip"`
	IPSource   string              `json:"ip_source"`             // откуда взяли: x-forwarded-for / socket / ...
	IPBehind   bool                `json:"ip_behind_proxy"`       // клиент сам за прокси/VPN: в XFF 2+ недоверенных записи
	IPType     string              `json:"ip_type"`               // IPv4 / IPv6
	IPClass    string              `json:"ip_class"`              // public / private / cgnat / loopback
	Ptr        []string            `json:"ptr,omitempty"`         // PTR-имена, если есть
	PtrMissing bool                `json:"ptr_missing,omitempty"` // PTR искали, но записи нет
	Geo        *geoip.Result       `json:"geo,omitempty"`
	ASNRange   *asnrange.Result    `json:"asn_ranges,omitempty"` // префиксы, анонсируемые AS
	UA         ua.Info             `json:"ua"`
	Lang       string              `json:"lang,omitempty"` // первая локаль Accept-Language
	Headers    map[string][]string `json:"headers"`
	ServerTime string              `json:"server_time"`        // RFC3339, UTC
	External   json.RawMessage     `json:"external,omitempty"` // опциональный ответ стороннего API
}

// handleInfo — полный отчёт одним JSON-документом.
func (c Config) handleInfo(w http.ResponseWriter, r *http.Request) {
	ip, src, behind := iputil.ClientIP(r, c.Trusted)

	resp := infoResponse{
		IP:         ip.String(),
		IPSource:   string(src),
		IPBehind:   behind,
		IPType:     iputil.Version(ip),
		IPClass:    iputil.Classify(ip),
		UA:         ua.Parse(r.UserAgent()),
		Lang:       firstLang(r.Header.Get("Accept-Language")),
		Headers:    sanitizedHeaders(r),
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	}

	// Гео+ASN только если база нашла хоть что-то; приватные адреса не ищем.
	isPublicIP := ip.IsValid() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback()
	if isPublicIP {
		if res := c.Geo.Lookup(ip); res.Found {
			resp.Geo = &res
		}
	}

	// PTR и диапазоны AS — независимые внешние запросы, гоняем их параллельно,
	// чтобы общий ответ ждал самого медленного, а не сумму двух.
	var wg sync.WaitGroup
	if isPublicIP && c.RDNS != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if names := c.RDNS.Lookup(r.Context(), ip.String()); len(names) > 0 {
				resp.Ptr = names
			} else {
				// Явно сообщаем «записи нет» — у многих операторов (мобильные
				// сети, часть хостеров) PTR для адресов просто не задан.
				resp.PtrMissing = true
			}
		}()
	}
	if resp.Geo != nil && resp.Geo.ASN != 0 && c.ASN != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, ok := c.ASN.ForASN(r.Context(), resp.Geo.ASN); ok {
				resp.ASNRange = &res
			}
		}()
	}
	wg.Wait()

	// Опциональное обогащение внешним API (выключено по умолчанию).
	if body, ok := c.Ext.Fetch(r.Context(), ip.String()); ok {
		resp.External = body
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(resp)
}

// handleHealth — живость + состояние баз (для ручной проверки и мониторинга).
func (c Config) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"version": c.Version,
		"city_db": c.Geo.Status(geoip.CityDB),
		"asn_db":  c.Geo.Status(geoip.ASNDB),
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

// handleASNPage — страница /asn/{num}: полный, сортируемый список префиксов AS.
// Данные берутся из того же кэша RIPEstat, что и для /api/v1/info, поэтому
// страница бесплатна для повторных просмотров. Язык по умолчанию — по стране
// посетителя (RU → русский, иначе английский), как и на главной; параметр
// ?lang=ru|en и переключатель в шапке имеют приоритет.
func (c Config) handleASNPage(w http.ResponseWriter, r *http.Request) {
	asn, err := strconv.ParseUint(r.PathValue("asn"), 10, 32)
	if err != nil || asn == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	res, ok := c.ASN.ForASN(r.Context(), uint32(asn))
	if !ok {
		http.Error(w, "ASN data unavailable", http.StatusBadGateway)
		return
	}

	// Язык страницы: ?lang= > страна посетителя из GeoIP (локальный mmap,
	// без внешних запросов) > английский.
	lang := ""
	switch r.URL.Query().Get("lang") {
	case "ru", "en":
		lang = r.URL.Query().Get("lang")
	}
	if lang == "" {
		if ip, _, _ := iputil.ClientIP(r, c.Trusted); ip.IsValid() &&
			ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() {
			if lookup := c.Geo.Lookup(ip); lookup.CountryCode == "RU" {
				lang = "ru"
			}
		}
	}
	if lang == "" {
		lang = "en"
	}

	payload, err := json.Marshal(map[string]any{
		"asn":      asn,
		"total":    res.Total,
		"prefixes": res.Prefixes,
		"updated":  res.UpdatedAt,
		"lang":     lang,
	})
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// __ASN_DATA__ — единственная подстановка; json.Marshal экранирует HTML-символы.
	_, _ = w.Write([]byte(strings.ReplaceAll(c.asnTemplate, "__ASN_DATA__", string(payload))))
}

// --- middleware ---

// securityHeaders ставит noindex и защитные заголовки на КАЖДЫЙ ответ,
// включая 404 и статику — поисковик не должен увидеть ничего индексируемого.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; "+
				"img-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}

// logMiddleware пишет в журнал метод, путь, статус и длительность.
// IP клиента НЕ пишется (флаг Config.LogIP включает) — посетители приватные.
func logMiddleware(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"dur_ms", float64(time.Since(start).Microseconds()) / 1000,
		}
		if cfg.LogIP {
			ip, _, _ := iputil.ClientIP(r, cfg.Trusted)
			attrs = append(attrs, "ip", ip.String())
		}
		slog.Info("http", attrs...)
	})
}

// statusRecorder запоминает статус ответа для журнала.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// recoverMiddleware превращает панику в 500, не роняя процесс.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("паника в хендлере", "err", v, "path", r.URL.Path)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// serveStatic отдаёт встроенные файлы с ETag-ревалидацией: браузер каждый раз
// спрашивает «изменилось ли?», и мы отвечаем 304, если файл тот же. Это даёт
// мгновенное обновление статики после релиза (без версионирования URL) и при
// этом экономию трафика между релизами. Файлы маленькие и уже в памяти.
func serveStatic(fsys fs.FS, name string, w http.ResponseWriter, r *http.Request) {
	if name == "" || strings.HasSuffix(name, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	content, err := fs.ReadFile(fsys, name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	sum := sha256.Sum256(content)
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
	w.Header().Set("Cache-Control", "no-cache") // всегда ревалидируем по ETag
	// ServeContent сам обработает If-None-Match → 304 и подберёт Content-Type
	// по расширению имени файла.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}

// --- вспомогательные ---

// sanitizedHeaders — заголовки запроса для JSON-ответа с ограничением длины.
func sanitizedHeaders(r *http.Request) map[string][]string {
	out := make(map[string][]string, len(r.Header))
	for k, vs := range r.Header {
		cleaned := make([]string, 0, len(vs))
		for _, v := range vs {
			if len(v) > 300 { // защита от аномально длинных значений
				v = v[:300] + "…"
			}
			cleaned = append(cleaned, v)
		}
		out[k] = cleaned
	}
	return out
}

// firstLang извлекает первый (самый приоритетный) язык из Accept-Language.
func firstLang(al string) string {
	if al == "" {
		return ""
	}
	first := strings.TrimSpace(strings.SplitN(al, ",", 2)[0])
	// "ru-RU" → оставляем как есть с регионом
	return strings.TrimSpace(strings.SplitN(first, ";", 2)[0])
}
