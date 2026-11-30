package server

// Тесты вспомогательных функций хендлеров.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFirstLang(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"ru-RU,ru;q=0.9,en-US;q=0.8", "ru-RU"},
		{"en-US,en;q=0.9", "en-US"},
		{"", ""},
		{"  ru , en ", "ru"},
		{"de-DE;q=0.9", "de-DE"},
	}
	for _, tc := range cases {
		if got := firstLang(tc.in); got != tc.want {
			t.Errorf("firstLang(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizedHeadersTruncates(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	long := make([]byte, 400)
	for i := range long {
		long[i] = 'a'
	}
	r.Header.Set("X-Long", string(long))
	r.Header.Set("X-Short", "ok")

	out := sanitizedHeaders(r)
	// 300 байт 'a' + многобайтовое «…» (3 байта в UTF-8)
	if got := out["X-Long"][0]; len(got) != 303 || !strings.HasSuffix(got, "…") {
		t.Errorf("длинный заголовок не усечён: len=%d", len(got))
	}
	if got := out["X-Short"][0]; got != "ok" {
		t.Errorf("короткий заголовок изменён: %q", got)
	}
}
