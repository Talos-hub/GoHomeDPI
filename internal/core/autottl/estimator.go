// Package autottl оценивает расстояние до сервера по TTL входящих пакетов.
//
// Сервер отдаёт пакет с начальным TTL (64, 128 или 255), каждый маршрутизатор
// уменьшает его на единицу. Значит число хопов = начальный TTL - наблюдаемый.
// Фейк с TTL = хопы-1 дойдёт до DPI, но умрёт на последнем маршрутизаторе и не
// попадёт на сервер — ровно то, что нужно.
package autottl

import (
	"sync"
	"time"
)

const defaultRetention = 5 * time.Minute

type entry struct {
	hops int
	seen time.Time
}

// Estimator запоминает оценку хопов для серверов.
type Estimator struct {
	mu      sync.Mutex
	entries map[string]entry
	ttl     time.Duration
	now     func() time.Time
}

// New создаёт оценщик; ttl — сколько помнить последнее наблюдение.
func New(ttl time.Duration) *Estimator {
	if ttl <= 0 {
		ttl = defaultRetention
	}
	return &Estimator{
		entries: make(map[string]entry),
		ttl:     ttl,
		now:     time.Now,
	}
}

// Observe учитывает TTL пакета, пришедшего от сервера.
//
// Возвращает число хопов, если TTL правдоподобен.
func (e *Estimator) Observe(server string, ttl uint8) (int, bool) {
	if ttl == 0 {
		return 0, false
	}

	base := 64
	switch {
	case ttl > 128:
		base = 255
	case ttl > 64:
		base = 128
	}

	hops := base - int(ttl)
	if hops < 1 || hops > 64 {
		return 0, false
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.entries[server] = entry{hops: hops, seen: e.now()}
	return hops, true
}

// Hops возвращает последнюю оценку для сервера.
func (e *Estimator) Hops(server string) (int, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	value, ok := e.entries[server]
	if !ok {
		return 0, false
	}
	if e.now().Sub(value.seen) > e.ttl {
		delete(e.entries, server)
		return 0, false
	}
	return value.hops, true
}

// FakeTTL возвращает TTL для фейкового пакета.
//
// Хопы-1: пакет проходит все маршрутизаторы до последнего и умирает на нём.
// Для сервера на соседнем хосте оценка бесполезна — вернём false, и вызывающий
// код оставит настроенное значение.
func (e *Estimator) FakeTTL(server string) (int, bool) {
	hops, ok := e.Hops(server)
	if !ok || hops < 2 {
		return 0, false
	}
	return hops - 1, true
}

// Prune удаляет устаревшие наблюдения.
func (e *Estimator) Prune() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := e.now()
	removed := 0
	for server, value := range e.entries {
		if now.Sub(value.seen) > e.ttl {
			delete(e.entries, server)
			removed++
		}
	}
	return removed
}
