package app

import (
	"context"
	"fmt"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// Settings — чтение и проверка конфигурации.
type Settings struct {
	Config ports.ConfigRepo
}

// Load читает конфигурацию и проверяет её.
func (s *Settings) Load(ctx context.Context) (model.Config, error) {
	cfg, err := s.Config.Load(ctx)
	if err != nil {
		return model.Config{}, err
	}
	if err := validate.Config(cfg); err != nil {
		return model.Config{}, fmt.Errorf("%s: %w", s.Config.Path(), err)
	}
	return cfg, nil
}

// Path возвращает путь к файлу конфигурации.
func (s *Settings) Path() string {
	return s.Config.Path()
}
