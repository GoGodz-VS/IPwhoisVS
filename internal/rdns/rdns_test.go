package rdns

// Тестируем кэш-путь Lookup: попадание в кэш не должно делать сетевой запрос
// (net.DefaultResolver здесь не вызывается, поэтому тест безопасен офлайн).

import (
	"context"
	"testing"
	"time"
)

func TestLookupCacheHit(t *testing.T) {
	r := New(nil)
	// Готовим кэш напрямую: в тесте недопустимо ходить в сеть.
	r.store("203.0.113.10", []string{"host.example.test"}, posTTL)

	got := r.Lookup(context.Background(), "203.0.113.10")
	if len(got) != 1 || got[0] != "host.example.test" {
		t.Fatalf("Lookup из кэша = %v, want [host.example.test]", got)
	}
}

func TestLookupNegativeCacheHit(t *testing.T) {
	r := New(nil)
	r.store("203.0.113.11", nil, time.Minute) // «записи нет», запомнено

	got := r.Lookup(context.Background(), "203.0.113.11")
	if got != nil {
		t.Fatalf("Lookup по отрицательному кэшу = %v, want nil", got)
	}
}

func TestNilResolver(t *testing.T) {
	var r *Resolver
	if got := r.Lookup(context.Background(), "203.0.113.12"); got != nil {
		t.Fatalf("Lookup на nil-резолвере = %v, want nil", got)
	}
}
