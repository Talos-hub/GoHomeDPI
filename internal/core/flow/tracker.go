// Package flow хранит состояние TCP-потоков: без него невозможно отличить
// первый пакет от ретрансмита, а ретрансмит нельзя обрабатывать как новый
// ClientHello — иначе DPI увидит целый пакет.
package flow

import (
	"sync"
	"time"
)

// Key идентифицирует направление потока.
type Key struct {
	SrcIP   string
	DstIP   string
	SrcPort uint16
	DstPort uint16
}

// Observation — что трекер знает о текущем сегменте.
type Observation struct {
	// FirstPayload — это первый сегмент с данными в потоке.
	FirstPayload bool
	// Retransmit — сегмент целиком укладывается в уже виденные данные.
	Retransmit bool
	// Host — хост, определённый ранее (например, из SNI).
	Host string
}

// State — накопленное состояние потока.
type State struct {
	MaxSeq      uint32
	HasPayload  bool
	Segments    int
	Retransmits int
	LastSeen    time.Time
	Host        string
}

// Tracker отслеживает потоки и чистит давно неактивные.
type Tracker struct {
	mu     sync.Mutex
	states map[Key]*State
	ttl    time.Duration
}

// New создаёт трекер; ttl — сколько хранить неактивный поток.
func New(ttl time.Duration) *Tracker {
	if ttl <= 0 {
		ttl = time.Minute
	}
	return &Tracker{states: make(map[Key]*State), ttl: ttl}
}

// Observe учитывает сегмент и сообщает, что о нём известно.
//
// payloadLen == 0 (чистый ACK/SYN без данных) состояние не меняет.
func (t *Tracker) Observe(key Key, seq uint32, payloadLen int, now time.Time) Observation {
	if payloadLen <= 0 {
		t.mu.Lock()
		defer t.mu.Unlock()
		if state, ok := t.states[key]; ok {
			state.LastSeen = now
			return Observation{Host: state.Host}
		}
		return Observation{}
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	state, ok := t.states[key]
	if !ok {
		state = &State{MaxSeq: seq, LastSeen: now}
		t.states[key] = state
	}

	observation := Observation{Host: state.Host}
	end := seq + uint32(payloadLen)

	switch {
	case !state.HasPayload:
		observation.FirstPayload = true
		state.HasPayload = true
		state.MaxSeq = end
		state.Segments++
	case seq < state.MaxSeq && end <= state.MaxSeq:
		// Полностью внутри уже виденного — ретрансмит.
		observation.Retransmit = true
		state.Retransmits++
	case end > state.MaxSeq:
		state.MaxSeq = end
		state.Segments++
	}

	state.LastSeen = now
	return observation
}

// SetHost запоминает хост, определённый для потока.
func (t *Tracker) SetHost(key Key, host string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if state, ok := t.states[key]; ok {
		state.Host = host
	}
}

// Lookup возвращает копию состояния и признак наличия.
func (t *Tracker) Lookup(key Key) (State, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state, ok := t.states[key]
	if !ok {
		return State{}, false
	}
	return *state, true
}

// Prune удаляет потоки, неактивные дольше ttl.
func (t *Tracker) Prune(now time.Time) int {
	t.mu.Lock()
	defer t.mu.Unlock()

	removed := 0
	for key, state := range t.states {
		if now.Sub(state.LastSeen) > t.ttl {
			delete(t.states, key)
			removed++
		}
	}
	return removed
}

// Len возвращает количество отслеживаемых потоков.
func (t *Tracker) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.states)
}
