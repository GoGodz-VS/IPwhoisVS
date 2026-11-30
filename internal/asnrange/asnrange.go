// Package asnrange — диапазоны (префиксы), которые автономная система
// анонсирует в BGP, по данным RIPEstat (stat.ripe.net).
//
// Почему RIPEstat: официальное API RIPE NCC, агрегирует данные RIPE RIS и
// RouteViews, без регистрации и ключей, щедрые лимиты. Источник покрывает
// все RIR, включая ARIN/APNIC/LACNIC/AFRINIC.
//
// Осторожность: это внешний HTTP-запрос на каждый НОВЫЙ ASN, поэтому
// (1) таймаут 5 секунд, (2) кэш на 24 часа (префиксы меняются медленно),
// (3) не более 64 ASN в кэше, (4) не более 500 префиксов на ASN в ответе —
// крупные AS (МТС, DE-CIX-хостеры) анонсируют тысячи сетей, весь список
// в JSON не нужен,Total сохраняем честно.
//
// Отключается флагом -asn-ranges=false (env IPWHOIS_ASN_RANGES=0).
package asnrange

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

const (
	ripestatURL = "https://stat.ripe.net/data/announced-prefixes/data.json?resource=AS%d"
	timeout     = 5 * time.Second
	cacheTTL    = 24 * time.Hour
	maxASNs     = 64
	maxPrefixes = 500
)

// Result — диапазоны одного ASN для JSON-ответа.
type Result struct {
	ASN       uint32   `json:"asn"`
	Total     int      `json:"total"`              // всего префиксов анонсирует AS
	Prefixes  []string `json:"prefixes"`           // до 500 штук (обрезано, см. Total)
	UpdatedAt string   `json:"updated_at"`         // когда забрали из RIPEstat
}

type Client struct {
	hc    *http.Client
	mu    sync.Mutex
	cache map[uint32]cacheEntry
}

type cacheEntry struct {
	res     Result
	expires time.Time
}

// New создаёт клиент. Всегда валиден; отключение — nil в Config.
func New() *Client {
	return &Client{
		hc: &http.Client{Timeout: timeout},
		cache: make(map[uint32]cacheEntry),
	}
}

// ForASN возвращает диапазоны ASN или ok=false (выключено / RIPEstat недоступен).
func (c *Client) ForASN(ctx context.Context, asn uint32) (Result, bool) {
	if c == nil || asn == 0 {
		return Result{}, false
	}

	// --- Кэш ---
	c.mu.Lock()
	if e, ok := c.cache[asn]; ok && time.Now().Before(e.expires) {
		c.mu.Unlock()
		return e.res, true
	}
	c.mu.Unlock()

	// --- Запрос к RIPEstat ---
	url := fmt.Sprintf(ripestatURL, asn)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Result{}, false
	}
	// RIPEstat просит осмысленный User-Agent с контактами/проектом.
	req.Header.Set("User-Agent", "ipwhois/1.0 (self-hosted IP info service)")
	resp, err := c.hc.Do(req)
	if err != nil {
		slog.Warn("RIPEstat недоступен", "asn", asn, "err", err)
		return Result{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("RIPEstat вернул не 200", "asn", asn, "status", resp.StatusCode)
		return Result{}, false
	}

	// Минимум структуры: нас интересует только data.prefixes[].prefix.
	var parsed struct {
		Data struct {
			Prefixes []struct {
				Prefix string `json:"prefix"`
			} `json:"prefixes"`
		} `json:"data"`
	}
	// Декодируем только нужные поля — неизвестные json-декодер игнорирует сам.
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		slog.Warn("RIPEstat: не удалось разобрать ответ", "asn", asn, "err", err)
		return Result{}, false
	}

	res := Result{
		ASN:       asn,
		Total:     len(parsed.Data.Prefixes),
		Prefixes:  make([]string, 0, builtinMin(len(parsed.Data.Prefixes), maxPrefixes)),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for i, p := range parsed.Data.Prefixes {
		if i >= maxPrefixes {
			break
		}
		res.Prefixes = append(res.Prefixes, p.Prefix)
	}
	if res.Total == 0 {
		// Не кэшируем пустой результат надолго: возможно, временный сбой API.
		return res, true
	}

	c.store(asn, res)
	return res, true
}

func (c *Client) store(asn uint32, res Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) >= maxASNs {
		// Выметаем просроченные; если всё ещё переполнено — сбрасываем кэш.
		now := time.Now()
		for k, e := range c.cache {
			if now.After(e.expires) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= maxASNs {
			c.cache = make(map[uint32]cacheEntry)
		}
	}
	c.cache[asn] = cacheEntry{res: res, expires: time.Now().Add(cacheTTL)}
}

// builtinMin — обёртка над встроенным min (Go 1.21+) для читаемости.
func builtinMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}
