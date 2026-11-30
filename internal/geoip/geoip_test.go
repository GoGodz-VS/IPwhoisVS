package geoip

// Тесты чистых функций без обращения к базам: локализация имён и флаг-эмодзи.

import "testing"

func TestPickName(t *testing.T) {
	cases := []struct {
		name  string
		names map[string]string
		want  string
	}{
		{"русское приоритетнее", map[string]string{"en": "Russia", "ru": "Россия"}, "Россия"},
		{"английское как запасное", map[string]string{"de": "Russland", "en": "Russia"}, "Russia"},
		{"любое, если ru/en нет", map[string]string{"de": "Russland", "fr": "Russie"}, "Russland"},
		{"пустая карта", map[string]string{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickName(tc.names); got != tc.want {
				t.Errorf("pickName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFlagEmoji(t *testing.T) {
	if got := flagEmoji("RU"); got != "🇷🇺" {
		t.Errorf("flagEmoji(RU) = %q", got)
	}
	if got := flagEmoji("US"); got != "🇺🇸" {
		t.Errorf("flagEmoji(US) = %q", got)
	}
	if got := flagEmoji("R"); got != "" {
		t.Errorf("flagEmoji(однобуквенный) = %q, want пусто", got)
	}
	if got := flagEmoji("12"); got != "" {
		t.Errorf("flagEmoji(цифры) = %q, want пусто", got)
	}
}
