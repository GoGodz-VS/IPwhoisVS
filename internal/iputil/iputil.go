// Package iputil — извлечение реального IP клиента из HTTP-запроса.
//
// Цепочка: клиент → Caddy → наш сервис на 127.0.0.1.
// Caddy дописывает в X-Forwarded-For адрес сокета, который он видел сам.
// Клиент МОЖЕТ подложить свой XFF слева — поэтому берём крайний правый
// адрес и «проскакиваем» только адреса доверенных прокси (loopback).
package iputil

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Source — откуда получен IP (полезно для отладки и JSON-ответа).
type Source string

const (
	SourceSocket Source = "socket"          // RemoteAddr напрямую (нет доверенного прокси)
	SourceXFF    Source = "x-forwarded-for" // крайний правый недоверенный адрес XFF
	SourceXReal  Source = "x-real-ip"       // заголовок X-Real-IP, перезаписываемый Caddy
)

// ClientIP возвращает наиболее правдоподобный IP клиента и признак behind:
// клиент сам находится за прокси/VPN (в XFF больше одной недоверенной записи).
// Одна недоверенная запись означает прямое подключение — Caddy добавил XFF
// сам, а свои прокси клиент в этом случае не использовал.
//
// Логика доверия:
//  1. Если запрос пришёл НЕ с доверенного адреса — весь цепочке заголовков
//     веры нет, берём RemoteAddr как есть.
//  2. Если с доверенного — берём крайний правый недоверенный адрес из
//     X-Forwarded-For (его поставил наш Caddy по факту соединения).
//  3. XFF нет — используем X-Real-IP (Caddy перезаписывает его через
//     header_up X-Real-IP {remote_host}, так что клиентская подделка затирается).
//  4. Ничего нет — RemoteAddr.
func ClientIP(r *http.Request, trusted []*net.IPNet) (netip.Addr, Source, bool) {
	host := hostOf(r.RemoteAddr)
	remote, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, SourceSocket, false
	}
	remote = unmap(remote)

	if !isTrusted(remote, trusted) {
		return remote, SourceSocket, false
	}

	// --- Кандидат из X-Forwarded-For, справа налево ---
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		var (
			client netip.Addr
			src    Source
		)
		for i := len(parts) - 1; i >= 0; i-- {
			p := strings.TrimSpace(parts[i])
			ip, err := netip.ParseAddr(p)
			if err != nil {
				continue // мусор в заголовке — пропускаем
			}
			ip = unmap(ip)
			if isTrusted(ip, trusted) {
				continue // ещё один наш прокси в цепочке — скачем левее
			}
			if !client.IsValid() {
				client, src = ip, SourceXFF
				continue // дальше смотрим, есть ли цепочка левее (клиентский прокси)
			}
			return client, src, true // вторая недоверенная запись — клиент за прокси/VPN
		}
		if client.IsValid() {
			return client, src, false
		}
	}

	// --- Запасной вариант: X-Real-IP (перезаписывается Caddy) ---
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		if ip, err := netip.ParseAddr(xr); err == nil {
			return unmap(ip), SourceXReal, false
		}
	}

	return remote, SourceSocket, false
}

// Classify — человекочитаемый тип адреса: публичный, приватный, CGNAT и т.п.
func Classify(a netip.Addr) string {
	switch {
	case a.IsLoopback():
		return "loopback"
	case a.IsPrivate():
		return "private"
	case a.Is4In6():
		return Classify(unmap(a))
	case isCGNAT(a):
		return "cgnat" // 100.64.0.0/10 — CGNAT операторов
	case a.IsMulticast(), a.IsUnspecified(), a.IsLinkLocalUnicast():
		return "reserved"
	case a.Is4() && !a.IsValid():
		return "reserved"
	default:
		if a.IsGlobalUnicast() {
			return "public"
		}
		return "reserved"
	}
}

// Version возвращает "IPv4"/"IPv6".
func Version(a netip.Addr) string {
	if a.Is4() || a.Is4In6() {
		return "IPv4"
	}
	return "IPv6"
}

// --- служебные ---

func hostOf(addrPort string) string {
	if h, _, err := net.SplitHostPort(addrPort); err == nil {
		return h
	}
	return addrPort
}

// unmap превращает ::ffff:1.2.3.4 в 1.2.3.4 — так база GeoIP найдёт совпадение.
func unmap(a netip.Addr) netip.Addr {
	if a.Is4In6() {
		return a.Unmap()
	}
	return a
}

func isTrusted(a netip.Addr, nets []*net.IPNet) bool {
	if len(nets) == 0 {
		return false
	}
	ip := net.IP(a.AsSlice())
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// isCGNAT проверяет диапазон 100.64.0.0/10 (адреса NAT операторов связи).
func isCGNAT(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	b := a.As4()
	return b[0] == 100 && b[1] >= 64 && b[1] <= 127
}
