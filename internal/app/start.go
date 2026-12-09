package app

import (
	"context"
	"fmt"

	"github.com/Talos-hub/GoHomeDPI/internal/core/strategy"
	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// defaultProbeHost — хост, для которого показывается подобранная стратегия.
const defaultProbeHost = "www.youtube.com"

// Start готовит запуск: проверяет конфигурацию и строит стратегию.
type Start struct {
	Config ports.ConfigRepo
	Log    ports.Logger
}

// Run проверяет конфигурацию и сообщает о готовности стратегии.
//
// Сам перехват появится в фазе 2: без WinDivert запускать нечего, поэтому
// сценарий честно возвращает ports.ErrUnsupported, а не имитирует работу.
func (s *Start) Run(ctx context.Context) error {
	cfg, err := s.Config.Load(ctx)
	if err != nil {
		return fmt.Errorf("конфигурация: %w", err)
	}
	if err := validate.Config(cfg); err != nil {
		return fmt.Errorf("конфигурация %s: %w", s.Config.Path(), err)
	}

	resolution := strategy.Resolve(cfg, defaultProbeHost)
	profile := resolution.Profile
	if profile == "" {
		profile = "defaults"
	}

	s.Log.Info("стратегия готова",
		ports.Attr{Key: "host", Value: defaultProbeHost},
		ports.Attr{Key: "profile", Value: profile},
		ports.Attr{Key: "split_pos", Value: resolution.Strategy.SplitPos},
		ports.Attr{Key: "ttl", Value: resolution.Strategy.TTL},
		ports.Attr{Key: "fooling", Value: resolution.Strategy.Fooling},
		ports.Attr{Key: "quic_mode", Value: cfg.QUIC.Mode},
	)

	return fmt.Errorf("%w: перехват WinDivert появится в фазе 2; конфигурация и стратегия проверены", ports.ErrUnsupported)
}
