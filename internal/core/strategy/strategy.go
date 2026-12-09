// Package strategy превращает конфигурацию и разобранный ClientHello
// в конкретный план десинхронизации.
package strategy

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol"
)

// Segment — диапазон payload [Start, End), который пойдёт отдельным сегментом.
type Segment struct {
	Start int
	End   int
}

// Fake описывает фейковый пакет, который должен умереть на хопе DPI.
type Fake struct {
	// TTL == 0 означает «подобрать автоматически» (autottl).
	TTL     int
	Fooling []string
}

// Plan — готовый план обработки одного ClientHello.
type Plan struct {
	Host     string
	Segments []Segment
	Fake     *Fake
	// Repeats — сколько раз повторить инжект сегментов.
	Repeats int
}

// PlanClientHello строит план разреза ClientHello.
//
// Позиции split_pos заданы относительно начала payload (заголовок TLS-записи
// считается первым байтом). Позиции за пределами пакета отбрасываются; если не
// осталось ни одной — возвращается ошибка, чтобы не отправлять пакет наугад.
func PlanClientHello(payload []byte, cfg model.StrategyConfig) (Plan, error) {
	hello, err := protocol.ParseClientHello(payload)
	if err != nil {
		return Plan{}, err
	}

	positions := make([]int, 0, len(cfg.SplitPos))
	seen := make(map[int]bool, len(cfg.SplitPos))
	for _, position := range cfg.SplitPos {
		if position <= 0 || position >= len(payload) || seen[position] {
			continue
		}
		seen[position] = true
		positions = append(positions, position)
	}
	if len(positions) == 0 {
		return Plan{}, fmt.Errorf("split_pos не попадает в ClientHello длиной %d байт", len(payload))
	}
	sort.Ints(positions)

	segments := make([]Segment, 0, len(positions)+1)
	start := 0
	for _, position := range positions {
		segments = append(segments, Segment{Start: start, End: position})
		start = position
	}
	segments = append(segments, Segment{Start: start, End: len(payload)})

	repeats := cfg.Repeats
	if repeats <= 0 {
		repeats = 1
	}

	plan := Plan{
		Host:     hello.SNI,
		Segments: segments,
		Repeats:  repeats,
	}
	if cfg.TTL > 0 || len(cfg.Fooling) > 0 {
		plan.Fake = &Fake{TTL: cfg.TTL, Fooling: append([]string(nil), cfg.Fooling...)}
	}

	return plan, nil
}

// Resolution — результат выбора стратегии для хоста.
type Resolution struct {
	Strategy model.StrategyConfig
	// Profile — имя профиля; пусто, если сработали значения по умолчанию.
	Profile string
	// Matched — шаблон, который совпал с хостом.
	Matched string
	// OK — true, если хост попал под конкретное правило.
	OK bool
}

// Resolve выбирает стратегию для хоста: сначала явные правила Hosts, затем
// хосты профилей. Побеждает самый длинный (самый специфичный) шаблон.
func Resolve(cfg model.Config, host string) Resolution {
	host = normalizeHost(host)

	best := Resolution{Strategy: cfg.Defaults}

	profiles := make(map[string]model.Profile, len(cfg.Profiles))
	for _, profile := range cfg.Profiles {
		profiles[profile.Name] = profile
	}

	consider := func(pattern string, strategy model.StrategyConfig, profileName string) {
		pattern = normalizeHost(pattern)
		if pattern == "" {
			return
		}
		if !hostMatches(host, pattern) {
			return
		}
		if best.OK && len(pattern) <= len(best.Matched) {
			return
		}
		best = Resolution{Strategy: strategy, Profile: profileName, Matched: pattern, OK: true}
	}

	for _, rule := range cfg.Hosts {
		profile, exists := profiles[rule.Profile]
		if !exists {
			continue
		}
		consider(rule.Host, profile.Strategy, profile.Name)
	}
	for _, profile := range cfg.Profiles {
		for _, pattern := range profile.Hosts {
			consider(pattern, profile.Strategy, profile.Name)
		}
	}

	return best
}

// QUICTier — решение по UDP/443.
type QUICTier int

const (
	// QUICFrag — фрагментировать Initial.
	QUICFrag QUICTier = iota
	// QUICBlock — блокировать UDP/443, чтобы браузер ушёл в TCP.
	QUICBlock
	// QUICOFF — не вмешиваться.
	QUICOFF
)

func (t QUICTier) String() string {
	switch t {
	case QUICFrag:
		return "frag"
	case QUICBlock:
		return "block"
	case QUICOFF:
		return "off"
	default:
		return "unknown"
	}
}

// PlanQUIC реализует гибрид: сначала фрагментация, при подтверждённой неудаче —
// блокировка. Решение «залипает» на уровне вызывающего кода (кэш по хосту).
func PlanQUIC(policy model.QUICConfig, fragmentVerified, fragmentFailed bool) QUICTier {
	switch policy.Mode {
	case "off":
		return QUICOFF
	case "block":
		return QUICBlock
	case "frag":
		return QUICFrag
	default: // auto и всё неизвестное считаем авторежимом
		if fragmentFailed {
			return QUICBlock
		}
		if fragmentVerified {
			return QUICFrag
		}
		return QUICFrag
	}
}

func normalizeHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
}

func hostMatches(host, pattern string) bool {
	if host == pattern {
		return true
	}
	return strings.HasSuffix(host, "."+pattern)
}
