package flow_test

import (
	"testing"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/core/flow"
)

func TestObserveLifecycle(t *testing.T) {
	tracker := flow.New(time.Minute)
	key := flow.Key{SrcIP: "10.0.0.2", DstIP: "142.250.0.1", SrcPort: 50000, DstPort: 443}
	now := time.Unix(1000, 0)

	first := tracker.Observe(key, 100, 50, now)
	if !first.FirstPayload {
		t.Fatal("первый сегмент не отмечен как FirstPayload")
	}
	if first.Retransmit {
		t.Fatal("первый сегмент не может быть ретрансмитом")
	}

	next := tracker.Observe(key, 150, 20, now.Add(time.Millisecond))
	if next.FirstPayload || next.Retransmit {
		t.Fatalf("продолжение потока распознано неверно: %+v", next)
	}

	again := tracker.Observe(key, 100, 50, now.Add(2*time.Millisecond))
	if !again.Retransmit {
		t.Fatal("повтор сегмента не распознан как ретрансмит")
	}

	state, ok := tracker.Lookup(key)
	if !ok {
		t.Fatal("состояние потока потеряно")
	}
	if state.Segments != 2 {
		t.Fatalf("Segments = %d, ожидали 2", state.Segments)
	}
	if state.Retransmits != 1 {
		t.Fatalf("Retransmits = %d, ожидали 1", state.Retransmits)
	}
}

func TestObserveIgnoresEmptyPayload(t *testing.T) {
	tracker := flow.New(time.Minute)
	key := flow.Key{SrcIP: "10.0.0.2", DstIP: "142.250.0.1", SrcPort: 50000, DstPort: 443}

	observation := tracker.Observe(key, 1, 0, time.Now())
	if observation.FirstPayload || observation.Retransmit {
		t.Fatalf("пустой сегмент не должен создавать поток: %+v", observation)
	}
	if tracker.Len() != 0 {
		t.Fatalf("Len = %d, ожидали 0", tracker.Len())
	}
}

func TestPrune(t *testing.T) {
	tracker := flow.New(30 * time.Second)
	key := flow.Key{SrcIP: "10.0.0.2", DstIP: "142.250.0.1", SrcPort: 50000, DstPort: 443}
	start := time.Unix(2000, 0)

	tracker.Observe(key, 1, 10, start)
	if tracker.Len() != 1 {
		t.Fatalf("Len = %d, ожидали 1", tracker.Len())
	}

	if removed := tracker.Prune(start.Add(time.Minute)); removed != 1 {
		t.Fatalf("удалено %d потоков, ожидали 1", removed)
	}
	if tracker.Len() != 0 {
		t.Fatalf("Len = %d после очистки, ожидали 0", tracker.Len())
	}
}
