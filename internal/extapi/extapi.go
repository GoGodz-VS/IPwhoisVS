// Package extapi — опциональное обогащение данных от сторонних HTTP API.
//
// По умолчанию ВЫКЛЮЧЕНО: локальные базы DB-IP покрывают страну/город/ASN.
// Если понадобится сверяться с внешним сервисом (например, ipwho.is или
// ip-api.com), задайте переменную окружения:
//
//	IPWHOIS_EXTERNAL_URL=https://ipwho.is/{ip}
//
// Подстрока {ip} заменяется на адрес клиента. Каждый запрос выполняется с
// жёстким таймаутом; ответы кэшируются в памяти (TTL по умолчанию 1 час,
// не более 256 записей), чтобы не упереться в лимиты стороннего API.
package extapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	envURL         = "IPWHOIS_EXTERNAL_URL"
	defaultTimeout = 4 * time.Second
	defaultTTL     = time.Hour
	maxCacheKeys   = 256
)

// Client — потокобезопасный клиент с кэшем. Нулевое значение = выключен.
type Client struct {
	urlTmpl string // шаблон URL с {ip}
	hc      *http.Client
	ttl     time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	body    json.RawMessage
	expires time.Time
}

// NewFromEnv собирает клиент из переменных окружения.
// Возвращает всегда валидный объект (выключенный, если env пуст).
func NewFromEnv() *Client {
	tmpl := strings.TrimSpace(os.Getenv(envURL))
	if tmpl == "" {
		return &Client{}
	}
	// Грубая проверка шаблона сразу на старте — чтобы не молча отдавать пустоту.
	if !strings.Contains(tmpl, "{ip}") {
		slog.Error(fmt.Sprintf("%s должен содержать подстроку {ip}; внешний API отключён", envURL))
		return &Client{}
	}
	return &Client{
		urlTmpl: tmpl,
		hc: &http.Client{
			Timeout: defaultTimeout,
			// Редиректы следуем, но не более 3 — не даём превратить запрос в петлю.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return fmt.Errorf("слишком много редиректов")
				}
				return nil
			},
		},
		ttl:   defaultTTL,
		cache: make(map[string]cacheEntry),
	}
}

// Describe — строка для лога старта.
func (c *Client) Describe() string {
	if !c.enabled() {
		return "выключен"
	}
	// Прячем возможные токены в URL: показываем только хост.
	if u, err := url.Parse(c.urlTmpl); err == nil {
		return "включён (" + u.Host + ", timeout " + c.hc.Timeout.String() + ")"
	}
	return "включён"
}

func (c *Client) enabled() bool { return c != nil && c.urlTmpl != "" }

// Fetch возвращает сырой JSON стороннего API по адресу клиента.
// Второе возвращаемое значение false = данных нет (выключено, кэш истёк и
// внешний сервис недоступен и т.п.) — вызывающий код просто опускает поле.
func (c *Client) Fetch(ctx context.Context, ip string) (json.RawMessage, bool) {
	if !c.enabled() {
		return nil, false
	}

	// --- Кэш: попадание возвращает копию тела без похода в сеть ---
	c.mu.Lock()
	if e, ok := c.cache[ip]; ok && time.Now().Before(e.expires) {
		c.mu.Unlock()
		return e.body, true
	}
	c.mu.Unlock()

	// --- Запрос в сеть (вне блокировки: сериализовать внешние походы не нужно) ---
	url := strings.ReplaceAll(c.urlTmpl, "{ip}", url.PathEscape(ip))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", "ipwhois/1.0")
	resp, err := c.hc.Do(req)
	if err != nil {
		slog.Warn("внешний API недоступен", "err", err)
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("внешний API вернул не 200", "status", resp.StatusCode)
		return nil, false
	}

	// Ограничиваем размер ответа: сторонний API не должен раздуть память.
	body := json.RawMessage(make([]byte, 0, 512))
	buf := make([]byte, 4096)
	for n := 0; len(body) < 256*1024; {
		n, err = resp.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
		}
		if err != nil {
			break
		}
	}
	if !json.Valid(body) {
		return nil, false
	}

	// --- В кэш ---
	c.mu.Lock()
	if len(c.cache) >= maxCacheKeys {
		// Простая гигиена: выметаем просроченные; если всё ещё переполнено — сбрасываем.
		now := time.Now()
		for k, e := range c.cache {
			if now.After(e.expires) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= maxCacheKeys {
			c.cache = make(map[string]cacheEntry)
		}
	}
	c.cache[ip] = cacheEntry{body: body, expires: time.Now().Add(c.ttl)}
	c.mu.Unlock()

	return body, true
}
