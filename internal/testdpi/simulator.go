// Package testdpi — симулятор DPI для тестов и отладки стратегий.
//
// Симулятор повторяет ключевое свойство настоящего DPI: он либо умеет
// собирать TCP-поток (reassembly), либо смотрит только первый сегмент.
// Именно от этого зависит, сработает ли разрез ClientHello.
package testdpi

import (
	"sync"

	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol"
)

// Simulator имитирует DPI с реассемблингом или без него.
type Simulator struct {
	reassembly bool

	mu    sync.Mutex
	flows map[string]*flowState
}

type flowState struct {
	buffer   []byte
	next     uint32
	started  bool
	segments int
}

// Result — что «увидел» DPI после очередного сегмента.
type Result struct {
	// Segments — сколько сегментов потока обработано.
	Segments int
	// SNI — имя хоста, если DPI смог его разобрать.
	SNI string
	// Buffered — сколько байт накоплено при реассемблинге.
	Buffered int
}

// New создаёт симулятор. reassembly=true — DPI собирает поток.
func New(reassembly bool) *Simulator {
	return &Simulator{reassembly: reassembly, flows: make(map[string]*flowState)}
}

// Feed скармливает симулятору один сегмент потока.
func (s *Simulator) Feed(key string, seq uint32, payload []byte) Result {
	s.mu.Lock()
	defer s.mu.Unlock()

	state, exists := s.flows[key]
	if !exists {
		state = &flowState{}
		s.flows[key] = state
	}
	if len(payload) == 0 {
		return Result{Segments: state.segments, Buffered: len(state.buffer)}
	}

	state.segments++

	if !s.reassembly {
		// Без реассемблинга DPI разбирает только первый сегмент потока.
		if state.segments > 1 {
			return Result{Segments: state.segments}
		}
		return Result{Segments: state.segments, SNI: detect(payload)}
	}

	switch {
	case !state.started:
		state.started = true
		state.next = seq + uint32(len(payload))
		state.buffer = append(state.buffer, payload...)
	case seq == state.next:
		state.next = seq + uint32(len(payload))
		state.buffer = append(state.buffer, payload...)
	default:
		// Разрыв или дубликат: настоящий стек такое переживёт, симулятор — нет.
	}

	return Result{
		Segments: state.segments,
		SNI:      detect(state.buffer),
		Buffered: len(state.buffer),
	}
}

func detect(payload []byte) string {
	hello, err := protocol.ParseClientHello(payload)
	if err != nil {
		return ""
	}
	return hello.SNI
}
