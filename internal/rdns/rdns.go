// Package rdns — обратный DNS (PTR) для IP клиента.
//
// Зачем: PTR-имя хоста — вторичная, но полезная подсказка (dns.google у 8.8.8.8,
// имя хоста хостера у VPS-адресов). Запрос идёт к системному резолверу из
// /etc/resolv.conf (на VPS — обычно провайдерский или 127.0.0.53).
//
// Осторожность: каждое обращение — внешний DNS-запрос, поэтому (1) таймаут 2
// секунды, чтобы медленный резолвер не тормозил страницу, (2) кэш: положительные
// ответы 10 минут, отрицательные 5 минут, не более 256 записей — повторные
// посетители с одного адреса не порождают новых запросов.
//
// Приватность: резолвер видит запрашиваемые IP — это стандартное поведение
// любого сервиса с обратным DNS; отключается флагом -rdns=false.
package rdns

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	posTTL   = 10 * time.Minute
	negTTL   = 5 * time.Minute
	timeout  = 2 * time.Second
	maxNames = 4        // берём первую PTR-запись, больше не нужно
	maxKeys  = 256
)

// Resolver — потокобезопасный кэширующий резолвер PTR.
type Resolver struct {
	res   *net.Resolver
	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	names   []string
	expires time.Time
}

// New создаёт резолвер. res == nil — системный (net.DefaultResolver).
func New(res *net.Resolver) *Resolver {
	return &Resolver{
		res:   res,
		cache: make(map[string]cacheEntry),
	}
}

// Lookup возвращает PTR-имена адреса или nil (нет записи / таймаут / выключен).
// Никогда не возвращает ошибку: PTR — необязательная приправа к ответу.
func (r *Resolver) Lookup(ctx context.Context, ip string) []string {
	if r == nil {
		return nil
	}

	// --- Кэш ---
	r.mu.Lock()
	if e, ok := r.cache[ip]; ok && time.Now().Before(e.expires) {
		r.mu.Unlock()
		return e.names
	}
	r.mu.Unlock()

	// --- Запрос с жёстким таймаутом (вне блокировки) ---
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	names, err := r.res.LookupAddr(cctx, ip)
	if err != nil || len(names) == 0 {
		r.store(ip, nil, negTTL) // запоминаем и «нет записи» — чтобы не спрашивать повторно
		return nil
	}

	// Чистим: снимаем завершающие точки, режем длину и количество.
	cleaned := make([]string, 0, maxNames)
	for i, n := range names {
		if i >= maxNames {
			break
		}
		n = strings.TrimSuffix(n, ".")
		if len(n) > 120 {
			n = n[:120] + "…"
		}
		cleaned = append(cleaned, n)
	}

	r.store(ip, cleaned, posTTL)
	return cleaned
}

func (r *Resolver) store(ip string, names []string, ttl time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) >= maxKeys {
		// Простая гигиена: выметаем просроченные; если переполнено — сбрасываем.
		now := time.Now()
		for k, e := range r.cache {
			if now.After(e.expires) {
				delete(r.cache, k)
			}
		}
		if len(r.cache) >= maxKeys {
			r.cache = make(map[string]cacheEntry)
		}
	}
	r.cache[ip] = cacheEntry{names: names, expires: time.Now().Add(ttl)}
}
