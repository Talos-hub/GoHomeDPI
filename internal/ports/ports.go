// Package ports объявляет интерфейсы между ядром и инфраструктурой.
//
// Ядро зависит только от этих интерфейсов; реализации живут в internal/adapters.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

// ErrUnsupported возвращается, когда возможность ещё не реализована.
var ErrUnsupported = errors.New("ещё не реализовано")

// ErrClosed возвращается при работе с закрытым ресурсом.
var ErrClosed = errors.New("ресурс закрыт")

// PacketIO — перехват и отправка пакетов (реализация: WinDivert).
//
// Send принимает уже готовые кадры: ядро само собирает байты и считает
// контрольные суммы, адаптер только выполняет системные вызовы.
type PacketIO interface {
	// Recv блокируется до следующего кадра или отмены контекста.
	Recv(ctx context.Context) (model.Frame, error)
	// Send отправляет кадры в порядке перечисления.
	Send(ctx context.Context, frames ...model.Frame) error
	// Close освобождает драйвер.
	Close() error
}

// Clock — источник времени; подменяется в тестах.
type Clock interface {
	Now() time.Time
}

// Attr — пара «ключ-значение» для структурного лога.
type Attr struct {
	Key   string
	Value any
}

// Logger — структурированный логгер.
type Logger interface {
	Debug(msg string, attrs ...Attr)
	Info(msg string, attrs ...Attr)
	Warn(msg string, attrs ...Attr)
	Error(msg string, attrs ...Attr)
}

// ConfigRepo — хранилище настроек (реализация: JSON-файл).
type ConfigRepo interface {
	// Load возвращает конфигурацию, создавая файл по умолчанию при отсутствии.
	Load(ctx context.Context) (model.Config, error)
	Save(ctx context.Context, cfg model.Config) error
	Path() string
}

// Prober — проверка доступности внешнего сервиса.
type Prober interface {
	// Check возвращает измеренный результат; ошибка означает, что проверку
	// невозможно было выполнить вообще (например, некорректный URL).
	Check(ctx context.Context, target model.CheckTarget) (model.CheckResult, error)
}
