package iputil

// Тесты извлечения реального IP — самая критичная логика сервиса.
// Если она сломается, все ответы будут врать, поэтому покрываем основные
// сценарии цепочек X-Forwarded-For и классификации адресов.

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

// стандартный список доверенных прокси как в проде: только loopback
var trustedLoopback = mustParseCIDRs("127.0.0.0/8,::1/128")

func mustParseCIDRs(list string) []*net.IPNet {
	var out []*net.IPNet
	for _, part := range splitComma(list) {
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			panic(err) // в тестах константы зашиты — ошибка означает опечатку в тесте
		}
		out = append(out, n)
	}
	return out
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func req(remote, xff string) *http.Request {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name       string
		remote     string
		xff        string
		want       string
		wantSrc    Source
		wantBehind bool
	}{
		{
			name:    "прямое соединение без прокси: XFF не верим",
			remote:  "203.0.113.5:44321",
			xff:     "1.2.3.4",
			want:    "203.0.113.5",
			wantSrc: SourceSocket,
		},
		{
			name:    "за Caddy: единственный XFF — реальный клиент, прямое подключение",
			remote:  "127.0.0.1:55555",
			xff:     "198.51.100.7",
			want:    "198.51.100.7",
			wantSrc: SourceXFF,
		},
		{
			name:    "за Caddy: одна запись после доверенных — тоже прямое подключение",
			remote:  "127.0.0.1:55555",
			xff:     "127.0.0.1, 198.51.100.7",
			want:    "198.51.100.7",
			wantSrc: SourceXFF,
		},
		{
			name:       "клиент за своим VPN: две недоверенные записи",
			remote:     "127.0.0.1:55555",
			xff:        "198.51.100.7, 203.0.113.99",
			want:       "203.0.113.99",
			wantSrc:    SourceXFF,
			wantBehind: true,
		},
		{
			name:       "подделка слева: берём крайний правый, цепочка = за прокси",
			remote:     "127.0.0.1:55555",
			xff:        "1.2.3.4, 198.51.100.7",
			want:       "198.51.100.7",
			wantSrc:    SourceXFF,
			wantBehind: true,
		},
		{
			name:    "мусор в XFF: игнорируем битые части",
			remote:  "127.0.0.1:55555",
			xff:     "not-an-ip, тоже-мусор",
			want:    "127.0.0.1",
			wantSrc: SourceSocket,
		},
		{
			name:    "IPv4, замаскированный в IPv6 (::ffff:)",
			remote:  "127.0.0.1:55555",
			xff:     "::ffff:8.8.8.8",
			want:    "8.8.8.8",
			wantSrc: SourceXFF,
		},
		{
			name:    "IPv6-клиент проходит как есть",
			remote:  "[::1]:55555",
			xff:     "2606:4700:4700::1111",
			want:    "2606:4700:4700::1111",
			wantSrc: SourceXFF,
		},
		{
			name:    "XFF пуст: fallback на X-Real-IP",
			remote:  "127.0.0.1:55555",
			xff:     "",
			want:    "9.9.9.9",
			wantSrc: SourceXReal,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := req(tc.remote, tc.xff)
			if tc.wantSrc == SourceXReal {
				r.Header.Set("X-Real-IP", "9.9.9.9")
			}
			got, src, behind := ClientIP(r, trustedLoopback)
			if got.String() != tc.want {
				t.Fatalf("ClientIP = %s, want %s", got, tc.want)
			}
			if src != tc.wantSrc {
				t.Fatalf("source = %s, want %s", src, tc.wantSrc)
			}
			if behind != tc.wantBehind {
				t.Fatalf("behind = %v, want %v", behind, tc.wantBehind)
			}
		})
	}
}

// Цепочка из двух доверенных прокси: доверенные адресы в XFF пропускаются.
func TestClientIPTrustedChain(t *testing.T) {
	trusted := mustParseCIDRs("127.0.0.0/8,::1/128,10.0.0.0/8")
	r := req("127.0.0.1:55555", "10.0.0.9, 198.51.100.7")
	got, src, behind := ClientIP(r, trusted)
	if got.String() != "198.51.100.7" {
		t.Fatalf("ClientIP = %s, want 198.51.100.7 (доверенный 10.0.0.9 должен пропускаться)", got)
	}
	if src != SourceXFF {
		t.Fatalf("source = %s, want x-forwarded-for", src)
	}
	if behind {
		t.Fatalf("behind = true, want false: слева только доверенный прокси")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		ip   string
		want string
	}{
		{"8.8.8.8", "public"},
		{"192.168.1.1", "private"},
		{"10.20.30.40", "private"},
		{"100.64.1.2", "cgnat"},
		{"100.127.255.255", "cgnat"},
		{"100.128.0.1", "public"}, // вне 100.64/10
		{"127.0.0.1", "loopback"},
		{"::1", "loopback"},
		{"fe80::1", "reserved"}, // link-local
		{"2606:4700::1111", "public"},
		{"fd12:3456::1", "private"}, // ULA fc00::/7
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.ip)
		if got := Classify(addr); got != tc.want {
			t.Errorf("Classify(%s) = %s, want %s", tc.ip, got, tc.want)
		}
	}
}

func TestVersion(t *testing.T) {
	if got := Version(netip.MustParseAddr("1.2.3.4")); got != "IPv4" {
		t.Errorf("Version(1.2.3.4) = %s", got)
	}
	if got := Version(netip.MustParseAddr("::ffff:1.2.3.4")); got != "IPv4" {
		t.Errorf("Version(4in6) = %s, want IPv4", got)
	}
	if got := Version(netip.MustParseAddr("2001:db8::1")); got != "IPv6" {
		t.Errorf("Version(2001:db8::1) = %s", got)
	}
}
