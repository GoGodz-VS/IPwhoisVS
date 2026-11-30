package ua

// Тесты разбора User-Agent: порядок правил критичен (Edge/Opera/Яндекс
// построены на Chromium и содержат "Chrome/"), поэтому фиксируем образцы.

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		name    string
		ua      string
		browser string
		version string
		os      string
		device  string
	}{
		{
			name:    "Chrome на Windows",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36",
			browser: "Chrome", version: "126.0.0.0", os: "Windows 10/11", device: "desktop",
		},
		{
			name:    "Edge распознаётся раньше Chrome",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.2210.91",
			browser: "Edge", version: "120.0.2210.91", os: "Windows 10/11", device: "desktop",
		},
		{
			name:    "Яндекс Браузер",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 YaBrowser/24.7.1.910 Safari/537.36",
			browser: "Яндекс Браузер", version: "24.7.1.910", os: "Windows 10/11", device: "desktop",
		},
		{
			name:    "Firefox",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:127.0) Gecko/20100101 Firefox/127.0",
			browser: "Firefox", version: "127.0", os: "Windows 10/11", device: "desktop",
		},
		{
			name:    "Safari берёт версию из Version/, не из Safari/",
			ua:      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4.1 Safari/605.1.15",
			browser: "Safari", version: "17.4.1", os: "macOS", device: "desktop",
		},
		{
			name:    "iPhone — мобильный",
			ua:      "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1",
			browser: "Safari", version: "17.5", os: "iOS", device: "mobile",
		},
		{
			name:    "Android-планшет: без Mobi",
			ua:      "Mozilla/5.0 (Linux; Android 13; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36",
			browser: "Chrome", version: "126.0.0.0", os: "Android 13", device: "tablet",
		},
		{
			name:    "Android-телефон: с Mobi",
			ua:      "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36",
			browser: "Chrome", version: "126.0.0.0", os: "Android 14", device: "mobile",
		},
		{
			name:    "curl",
			ua:      "curl/8.19.0",
			browser: "curl", version: "8.19.0", os: "Неизвестно", device: "desktop",
		},
		{
			name:    "робот помечается как bot",
			ua:      "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			browser: "Неизвестно", version: "", os: "Неизвестно", device: "bot",
		},
		{
			name:    "пустой UA",
			ua:      "",
			browser: "Неизвестно", version: "", os: "Неизвестно", device: "desktop",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.ua)
			if got.Browser != tc.browser {
				t.Errorf("Browser = %q, want %q", got.Browser, tc.browser)
			}
			if got.Version != tc.version {
				t.Errorf("Version = %q, want %q", got.Version, tc.version)
			}
			if got.OS != tc.os {
				t.Errorf("OS = %q, want %q", got.OS, tc.os)
			}
			if got.Device != tc.device {
				t.Errorf("Device = %q, want %q", got.Device, tc.device)
			}
			if got.Raw != tc.ua {
				t.Errorf("Raw должен сохраняться дословно")
			}
		})
	}
}
