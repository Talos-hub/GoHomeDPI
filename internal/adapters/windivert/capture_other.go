//go:build !windows

// Package windivert на не-Windows платформах недоступен.
package windivert

import (
	"context"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// Open возвращает ErrUnsupported: перехват реализован только для Windows.
func Open(string) (*Capture, error) {
	return nil, ports.ErrUnsupported
}

// Capture — заглушка для не-Windows сборок.
type Capture struct{}

// Recv всегда возвращает ErrUnsupported.
func (*Capture) Recv(context.Context) (model.Frame, error) {
	return model.Frame{}, ports.ErrUnsupported
}

// Send всегда возвращает ErrUnsupported.
func (*Capture) Send(context.Context, ...model.Frame) error {
	return ports.ErrUnsupported
}

// Close ничего не делает.
func (*Capture) Close() error { return nil }
