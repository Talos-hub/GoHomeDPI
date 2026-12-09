// Package desync превращает пойманный пакет в список действий: что отбросить,
// что отправить и в каком порядке.
package desync

import (
	"errors"
	"strings"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol"
	"github.com/Talos-hub/GoHomeDPI/internal/core/strategy"
)

// errFakeTTL — не удалось собрать фейковый пакет.
var errFakeTTL = errors.New("desync: не удалось собрать фейковый пакет")

// Decider применяет стратегию к кадрам.
type Decider struct {
	Config model.Config
}

// Decide возвращает действия для одного кадра.
//
// Не-TCP и не-ClientHello проходят без изменений: лучше пропустить пакет,
// чем сломать соединение, которое мы не поняли.
func (d *Decider) Decide(frame model.Frame) ([]model.Action, error) {
	if frame.Direction != model.DirectionOutbound {
		return passThrough(), nil
	}

	parsed, err := packet.Parse(frame.Data)
	if err != nil {
		return nil, err
	}
	if !parsed.IsTCP() || len(parsed.Payload) == 0 || !protocol.IsClientHello(parsed.Payload) {
		return passThrough(), nil
	}

	hello, err := protocol.ParseClientHello(parsed.Payload)
	if err != nil {
		return passThrough(), nil
	}

	resolution := strategy.Resolve(d.Config, hello.SNI)
	plan, err := strategy.PlanClientHello(parsed.Payload, resolution.Strategy)
	if err != nil {
		return nil, err
	}

	actions := make([]model.Action, 0, 2+len(plan.Segments)*plan.Repeats)
	// Исходный кадр не отправляем: вместо него уйдут сегменты.
	actions = append(actions, model.Action{Kind: model.ActionDrop})

	if plan.Fake != nil {
		fake, err := fakeFrame(parsed, hello, plan.Fake.TTL)
		if err != nil {
			return nil, err
		}
		actions = append(actions, model.Action{Kind: model.ActionInject, Frame: fake})
	}

	ranges := make([]packet.Range, 0, len(plan.Segments))
	for _, segment := range plan.Segments {
		ranges = append(ranges, packet.Range{Start: segment.Start, End: segment.End})
	}

	frames, err := parsed.SplitTCP(ranges)
	if err != nil {
		return nil, err
	}

	for repeat := 0; repeat < plan.Repeats; repeat++ {
		for _, raw := range frames {
			actions = append(actions, model.Action{
				Kind:  model.ActionInject,
				Frame: &model.Frame{Data: raw, Direction: frame.Direction},
			})
		}
	}

	return actions, nil
}

// fakeFrame собирает пакет-приманку: та же структура, но чужой SNI и малый TTL,
// чтобы пакет умер, не дойдя до сервера.
func fakeFrame(parsed *packet.Packet, hello *protocol.ClientHello, ttl int) (*model.Frame, error) {
	decoy := strings.Repeat("a", len(hello.SNI))
	payload, err := protocol.ReplaceSNI(parsed.Payload, decoy)
	if err != nil {
		return nil, err
	}

	raw, err := parsed.ReplacePayload(payload)
	if err != nil {
		return nil, err
	}

	fake, err := packet.Parse(raw)
	if err != nil {
		return nil, err
	}

	if ttl <= 0 {
		ttl = 4
	}
	withTTL := fake.WithTTL(uint8(ttl))
	if withTTL == nil {
		return nil, errFakeTTL
	}

	return &model.Frame{Data: withTTL, Direction: model.DirectionOutbound}, nil
}

func passThrough() []model.Action {
	return []model.Action{{Kind: model.ActionPass}}
}
