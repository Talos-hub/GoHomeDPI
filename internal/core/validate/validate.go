// Package validate проверяет конфигурацию до того, как она попадёт в ядро.
//
// Проверки намеренно строгие: молча проигнорированная опечатка в JSON
// оборачивается непонятным поведением на живом трафике.
package validate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

var (
	allowedLevels = map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
	}
	allowedFooling = map[string]bool{
		"none":      true,
		"badsum":    true,
		"md5sig":    true,
		"hopbyhop":  true,
		"hopbyhop2": true,
		"datanoack": true,
	}
	allowedQUICModes = map[string]bool{
		"auto":  true,
		"frag":  true,
		"block": true,
		"off":   true,
	}
)

// Config возвращает объединённую ошибку со всеми найденными проблемами.
func Config(cfg model.Config) error {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf(format, args...))
	}

	if cfg.Version != model.CurrentConfigVersion {
		add("version: ожидается %d, получено %d", model.CurrentConfigVersion, cfg.Version)
	}

	if !allowedLevels[cfg.Log.Level] {
		add("log.level: недопустимый уровень %q (debug, info, warn, error)", cfg.Log.Level)
	}
	if cfg.Log.MaxAgeDays < 0 || cfg.Log.MaxAgeDays > 3650 {
		add("log.max_age_days: должно быть от 0 до 3650, получено %d", cfg.Log.MaxAgeDays)
	}

	checkStrategy("defaults", cfg.Defaults, add)

	names := make(map[string]bool, len(cfg.Profiles))
	for index, profile := range cfg.Profiles {
		prefix := fmt.Sprintf("profiles[%d]", index)
		if strings.TrimSpace(profile.Name) == "" {
			add("%s.name: имя профиля не может быть пустым", prefix)
		} else if names[profile.Name] {
			add("%s.name: профиль %q объявлен повторно", prefix, profile.Name)
		}
		names[profile.Name] = true

		checkStrategy(prefix+".strategy", profile.Strategy, add)

		if len(profile.Hosts) == 0 {
			add("%s.hosts: у профиля нет ни одного хоста", prefix)
		}
		for hostIndex, host := range profile.Hosts {
			checkHost(fmt.Sprintf("%s.hosts[%d]", prefix, hostIndex), host, add)
		}
	}

	for index, rule := range cfg.Hosts {
		prefix := fmt.Sprintf("hosts[%d]", index)
		checkHost(prefix+".host", rule.Host, add)
		if rule.Profile != "" && !names[rule.Profile] {
			add("%s.profile: профиль %q не найден", prefix, rule.Profile)
		}
	}

	if !allowedQUICModes[cfg.QUIC.Mode] {
		add("quic.mode: недопустимый режим %q (auto, frag, block, off)", cfg.QUIC.Mode)
	}
	if cfg.QUIC.ProbeWindowMS != 0 && (cfg.QUIC.ProbeWindowMS < 100 || cfg.QUIC.ProbeWindowMS > 10000) {
		add("quic.probe_window_ms: должно быть от 100 до 10000, получено %d", cfg.QUIC.ProbeWindowMS)
	}
	if cfg.QUIC.StickyTTLMin < 0 || cfg.QUIC.StickyTTLMin > 1440 {
		add("quic.sticky_ttl_min: должно быть от 0 до 1440, получено %d", cfg.QUIC.StickyTTLMin)
	}

	if cfg.Autottl.Enabled {
		if cfg.Autottl.Min < 1 || cfg.Autottl.Max > 255 {
			add("autottl: границы должны быть в диапазоне 1..255, получено %d..%d", cfg.Autottl.Min, cfg.Autottl.Max)
		}
		if cfg.Autottl.Min > cfg.Autottl.Max {
			add("autottl: min (%d) больше max (%d)", cfg.Autottl.Min, cfg.Autottl.Max)
		}
	}

	return errors.Join(problems...)
}

func checkStrategy(prefix string, strategy model.StrategyConfig, add func(string, ...any)) {
	if strategy.TTL < 0 || strategy.TTL > 255 {
		add("%s.ttl: должно быть от 0 до 255, получено %d", prefix, strategy.TTL)
	}
	for index, position := range strategy.SplitPos {
		if position < 1 || position > 65535 {
			add("%s.split_pos[%d]: должно быть от 1 до 65535, получено %d", prefix, index, position)
		}
	}
	for index, fooling := range strategy.Fooling {
		if !allowedFooling[fooling] {
			add("%s.fooling[%d]: неизвестный приём %q", prefix, index, fooling)
		}
	}
	if strategy.Repeats < 0 || strategy.Repeats > 10 {
		add("%s.repeats: должно быть от 0 до 10, получено %d", prefix, strategy.Repeats)
	}
}

func checkHost(prefix, host string, add func(string, ...any)) {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		add("%s: хост не может быть пустым", prefix)
		return
	}
	if strings.ContainsAny(trimmed, "/ :") || strings.Contains(trimmed, "://") {
		add("%s: %q не является именем хоста (ожидается домен без схемы и пути)", prefix, host)
	}
}
