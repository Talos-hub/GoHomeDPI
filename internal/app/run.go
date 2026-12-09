package app

import (
	"context"
	"errors"

	"github.com/Talos-hub/GoHomeDPI/internal/core/autottl"
	"github.com/Talos-hub/GoHomeDPI/internal/core/desync"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// Run — цикл перехвата: кадр → решение → отправка.
type Run struct {
	Config ports.ConfigRepo
	IO     ports.PacketIO
	Log    ports.Logger
	// TTL — оценщик хопов до сервера; может быть nil.
	TTL *autottl.Estimator
}

// Run запускает обработку до отмены контекста или ошибки драйвера.
func (r *Run) Run(ctx context.Context) error {
	cfg, err := r.Config.Load(ctx)
	if err != nil {
		return err
	}
	if err := validate.Config(cfg); err != nil {
		return err
	}

	decider := desync.Decider{Config: cfg, TTL: r.ttlSource()}
	r.Log.Info("перехват запущен")

	for {
		frame, err := r.IO.Recv(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}

		// Входящие пакеты не трогаем, но по их TTL учимся расстоянию до сервера.
		r.observeServerTTL(frame)

		decision, err := decider.Decide(frame)
		if err != nil {
			// Не поняли пакет — отправляем как есть: сломать соединение хуже,
			// чем пропустить один кадр без обработки.
			r.Log.Warn("кадр не разобран, пропускаю",
				ports.Attr{Key: "error", Value: err.Error()})
			if sendErr := r.IO.Send(ctx, frame); sendErr != nil {
				return sendErr
			}
			continue
		}

		toSend := framesToSend(decision.Actions, frame)
		if len(toSend) == 0 {
			continue
		}

		if decision.Segments > 0 {
			r.Log.Info("разрез ClientHello",
				ports.Attr{Key: "host", Value: decision.Host},
				ports.Attr{Key: "segments", Value: decision.Segments},
				ports.Attr{Key: "fake_ttl", Value: decision.FakeTTL},
				ports.Attr{Key: "out", Value: len(toSend)})
		}

		if err := r.IO.Send(ctx, toSend...); err != nil {
			return err
		}
	}
}

// observeServerTTL запоминает TTL пакетов, пришедших от сервера на 443.
func (r *Run) observeServerTTL(frame model.Frame) {
	if r.TTL == nil || frame.Direction != model.DirectionInbound {
		return
	}

	parsed, err := packet.Parse(frame.Data)
	if err != nil || !parsed.IsTCP() || parsed.SrcPort != 443 {
		return
	}

	if hops, ok := r.TTL.Observe(parsed.Src.String(), parsed.TTL); ok {
		r.Log.Debug("оценка хопов до сервера",
			ports.Attr{Key: "server", Value: parsed.Src.String()},
			ports.Attr{Key: "hops", Value: hops})
	}
}

func (r *Run) ttlSource() desync.TTLSource {
	if r.TTL == nil {
		return nil
	}
	return r.TTL
}

// framesToSend превращает решения в кадры: pass — исходный, inject — новый,
// drop — ничего. Адрес перехвата наследуется от исходного кадра.
func framesToSend(actions []model.Action, original model.Frame) []model.Frame {
	frames := make([]model.Frame, 0, len(actions))
	for _, action := range actions {
		switch action.Kind {
		case model.ActionPass:
			frames = append(frames, original)
		case model.ActionInject:
			if action.Frame == nil {
				continue
			}
			injected := *action.Frame
			if injected.Addr == nil {
				injected.Addr = original.Addr
			}
			if injected.Timestamp.IsZero() {
				injected.Timestamp = original.Timestamp
			}
			frames = append(frames, injected)
		}
	}
	return frames
}
