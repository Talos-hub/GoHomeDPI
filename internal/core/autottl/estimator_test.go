package autottl_test

import (
	"testing"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/core/autottl"
)

func TestObserveAndFakeTTL(t *testing.T) {
	estimator := autottl.New(time.Minute)

	hops, ok := estimator.Observe("142.250.0.1", 55)
	if !ok {
		t.Fatal("ожидали оценку для TTL 55")
	}
	if hops != 9 {
		t.Fatalf("хопов %d, ожидали 9", hops)
	}

	fakeTTL, ok := estimator.FakeTTL("142.250.0.1")
	if !ok {
		t.Fatal("ожидали TTL для фейка")
	}
	if fakeTTL != 8 {
		t.Fatalf("TTL фейка %d, ожидали 8", fakeTTL)
	}
}

func TestObserveBase128(t *testing.T) {
	estimator := autottl.New(time.Minute)
	hops, ok := estimator.Observe("203.0.113.5", 122)
	if !ok || hops != 6 {
		t.Fatalf("хопов %d (ok=%v), ожидали 6", hops, ok)
	}
}

func TestUnknownServer(t *testing.T) {
	estimator := autottl.New(time.Minute)
	if _, ok := estimator.FakeTTL("198.51.100.1"); ok {
		t.Fatal("для неизвестного сервера оценки быть не должно")
	}
}

func TestNeighbourIsUseless(t *testing.T) {
	estimator := autottl.New(time.Minute)
	// TTL 64 при базе 64: сервер на соседнем хосте, фейк с TTL 0 бессмыслен.
	if _, ok := estimator.Observe("10.0.0.1", 64); ok {
		t.Fatal("нулевое число хопов не должно приниматься")
	}
}

func TestExpires(t *testing.T) {
	estimator := autottl.New(10 * time.Millisecond)
	if _, ok := estimator.Observe("142.250.0.1", 55); !ok {
		t.Fatal("не удалось записать наблюдение")
	}
	time.Sleep(20 * time.Millisecond)
	if _, ok := estimator.Hops("142.250.0.1"); ok {
		t.Fatal("устаревшее наблюдение должно исчезнуть")
	}
}
