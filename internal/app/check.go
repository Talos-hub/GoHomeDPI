// Package app содержит сценарии использования: проверка, запуск, настройки.
//
// Сценарии зависят только от ядра и портов, поэтому их можно тестировать
// с подставными адаптерами.
package app

import (
	"context"
	"fmt"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// Check проверяет доступность целей.
type Check struct {
	Prober ports.Prober
	Log    ports.Logger
}

// Run проверяет все цели по очереди и возвращает измеренные результаты.
func (c *Check) Run(ctx context.Context, targets []model.CheckTarget) ([]model.CheckResult, error) {
	results := make([]model.CheckResult, 0, len(targets))
	for _, target := range targets {
		result, err := c.Prober.Check(ctx, target)
		if err != nil {
			return results, fmt.Errorf("%s: %w", target.URL, err)
		}
		c.Log.Info("проверка доступности",
			ports.Attr{Key: "target", Value: result.Target},
			ports.Attr{Key: "ok", Value: result.OK},
			ports.Attr{Key: "status", Value: result.StatusCode},
			ports.Attr{Key: "total_ms", Value: result.TotalMS},
		)
		results = append(results, result)
	}
	return results, nil
}
