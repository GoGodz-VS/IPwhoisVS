// Package ua — минимальный парсер User-Agent без внешних библиотек.
//
// Задача — человеческое «Chrome 126 · Windows · desktop» для интерфейса,
// а не точная фингерпринт-аналитика. Правила упорядочены: сначала редкие
// браузеры, чей маркер встречается внутри строк других (Edge/Яндекс/Opera
// построены на Chromium и содержат "Chrome/"), потом Firefox, Chrome, Safari.
package ua

import "strings"

// Info — результат разбора User-Agent.
type Info struct {
	Browser string `json:"browser"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Device  string `json:"device"` // desktop / mobile / tablet / bot
	Raw     string `json:"raw"`    // как пришло — всегда показываем в <details>
}

// Parse разбирает строку User-Agent.
func Parse(ua string) Info {
	res := Info{Raw: ua, Device: "desktop", Browser: "Неизвестно", OS: "Неизвестно"}
	if ua == "" {
		return res
	}
	if isBot(ua) {
		res.Device = "bot"
	}

	// --- Браузер ---
	switch {
	case contains(ua, "YaBrowser/"):
		res.Browser, res.Version = "Яндекс Браузер", versionOf(ua, "YaBrowser/")
	case contains(ua, "Edg/"): // Edge на Chromium
		res.Browser, res.Version = "Edge", versionOf(ua, "Edg/")
	case contains(ua, "OPR/"), contains(ua, "Opera"):
		res.Browser, res.Version = "Opera", versionOf(ua, "OPR/")
	case contains(ua, "SamsungBrowser/"):
		res.Browser, res.Version = "Samsung Internet", versionOf(ua, "SamsungBrowser/")
	case contains(ua, "Firefox/"):
		res.Browser, res.Version = "Firefox", versionOf(ua, "Firefox/")
	case contains(ua, "Chrome/"):
		res.Browser, res.Version = "Chrome", versionOf(ua, "Chrome/")
	case contains(ua, "curl/"):
		res.Browser, res.Version = "curl", versionOf(ua, "curl/")
	case contains(ua, "Wget"):
		res.Browser, res.Version = "Wget", versionOf(ua, "Wget/")
	case contains(ua, "Go-http-client"):
		res.Browser, res.Version = "Go-http-client", ""
	case contains(ua, "Safari/") && contains(ua, "Version/"):
		// Настоящий Safari хранит версию в Version/x.y, а в Safari/x — метку движка.
		res.Browser, res.Version = "Safari", versionOf(ua, "Version/")
	}

	// --- ОС ---
	switch {
	case contains(ua, "Windows Phone"):
		res.OS = "Windows Phone"
	case contains(ua, "Windows NT 10.0"):
		res.OS = "Windows 10/11" // UA не различает — честно пишем обе
	case contains(ua, "Windows NT 6.3"):
		res.OS = "Windows 8.1"
	case contains(ua, "Windows NT 6.2"):
		res.OS = "Windows 8"
	case contains(ua, "Windows NT 6.1"):
		res.OS = "Windows 7"
	case contains(ua, "Windows"):
		res.OS = "Windows"
	case contains(ua, "iPhone"):
		res.OS = "iOS"
	case contains(ua, "iPad"):
		res.OS = "iPadOS"
	case contains(ua, "Mac OS X"), contains(ua, "Macintosh"):
		res.OS = "macOS"
	case contains(ua, "Android"):
		res.OS = "Android " + versionOf(ua, "Android ")
	case contains(ua, "CrOS"):
		res.OS = "ChromeOS"
	case contains(ua, "FreeBSD"):
		res.OS = "FreeBSD"
	case contains(ua, "Linux"):
		res.OS = "Linux"
	}

	// --- Устройство ---
	switch {
	case contains(ua, "iPad"), contains(ua, "Tablet"):
		res.Device = "tablet"
	case contains(ua, "iPhone"), contains(ua, "Mobi"):
		res.Device = "mobile"
	case contains(ua, "Android") && !contains(ua, "Mobi"):
		res.Device = "tablet" // Android без "Mobi" — планшет по соглашению Google
	case res.Device != "bot":
		res.Device = "desktop"
	}

	return res
}

// contains — регистрозависимый Contains с коротким именем для читаемости свитчей.
func contains(s, sub string) bool { return strings.Contains(s, sub) }

// versionOf достаёт версию после маркера: до ближайшего пробела/скобки/конца.
func versionOf(ua, marker string) string {
	i := strings.Index(ua, marker)
	if i < 0 {
		return ""
	}
	rest := ua[i+len(marker):]
	end := strings.IndexAny(rest, " ();,")
	if end < 0 {
		end = len(rest)
	}
	return rest[:end]
}

// isBot — грубый детектор роботов по характерным словам.
func isBot(ua string) bool {
	for _, w := range []string{"bot", "Bot", "BOT", "spider", "Spider", "crawl", "Crawl", "Slurp", "bingpreview", "GoogleHC", "Googlebot"} {
		if strings.Contains(ua, w) {
			return true
		}
	}
	return false
}
