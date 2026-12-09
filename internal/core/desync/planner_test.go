package desync_test

import (
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/desync"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet/packettest"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
)

type staticTTL int

func (s staticTTL) FakeTTL(string) (int, bool) { return int(s), true }

func buildFrame(t *testing.T) (*packet.Packet, model.Frame) {
	t.Helper()

	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	raw, err := packettest.BuildIPv4TCP(hello, 1000)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}
	parsed, err := packet.Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return parsed, model.Frame{Data: raw, Direction: model.DirectionOutbound}
}

func TestDecideSplitsClientHelloAndFakes(t *testing.T) {
	_, frame := buildFrame(t)

	decider := desync.Decider{Config: model.DefaultConfig()}
	decision, err := decider.Decide(frame)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if decision.Host != "www.youtube.com" {
		t.Fatalf("host = %q", decision.Host)
	}
	if decision.Segments != 3 {
		t.Fatalf("сегментов %d, ожидали 3", decision.Segments)
	}
	if len(decision.Actions) < 3 {
		t.Fatalf("ожидали drop + fake + сегменты, получили %d действий", len(decision.Actions))
	}
	if decision.Actions[0].Kind != model.ActionDrop {
		t.Fatalf("первое действие %v, ожидали drop", decision.Actions[0].Kind)
	}

	var (
		reassembled []byte
		fakeSNI     string
		segments    int
	)

	for _, action := range decision.Actions[1:] {
		if action.Frame == nil {
			t.Fatal("инжект без кадра")
		}
		parsed, err := packet.Parse(action.Frame.Data)
		if err != nil {
			t.Fatalf("Parse инжекта: %v", err)
		}
		if err := packet.ValidateChecksums(action.Frame.Data); err != nil {
			t.Fatalf("контрольные суммы: %v", err)
		}

		if parsed.TTL == 8 {
			fakeHello, err := protocol.ParseClientHello(parsed.Payload)
			if err != nil {
				t.Fatalf("разбор фейка: %v", err)
			}
			fakeSNI = fakeHello.SNI
			continue
		}

		segments++
		reassembled = append(reassembled, parsed.Payload...)
	}

	if segments != 3 {
		t.Fatalf("сегментов %d, ожидали 3 (split_pos [1,2])", segments)
	}
	if fakeSNI == "" || fakeSNI == "www.youtube.com" {
		t.Fatalf("фейк должен нести другой SNI, получили %q", fakeSNI)
	}
	if decision.FakeTTL != 8 {
		t.Fatalf("FakeTTL = %d", decision.FakeTTL)
	}

	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	if string(reassembled) != string(hello) {
		t.Fatal("склейка сегментов не совпала с исходным ClientHello")
	}
}

func TestDecideUsesAutottl(t *testing.T) {
	_, frame := buildFrame(t)

	cfg := model.DefaultConfig()
	cfg.Autottl.Enabled = true
	cfg.Defaults.TTL = 1
	cfg.Profiles[0].Strategy.TTL = 1

	decider := desync.Decider{Config: cfg, TTL: staticTTL(5)}
	decision, err := decider.Decide(frame)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if decision.FakeTTL != 5 {
		t.Fatalf("FakeTTL = %d, ожидали подсказку autottl 5", decision.FakeTTL)
	}

	for _, action := range decision.Actions {
		if action.Kind != model.ActionInject || action.Frame == nil {
			continue
		}
		parsed, err := packet.Parse(action.Frame.Data)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if parsed.TTL == 5 {
			return
		}
	}
	t.Fatal("фейк с TTL 5 не найден")
}

func TestDecidePassesNonClientHello(t *testing.T) {
	raw, err := packettest.BuildIPv4TCP([]byte("GET / HTTP/1.1\r\n"), 1)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	decider := desync.Decider{Config: model.DefaultConfig()}
	decision, err := decider.Decide(model.Frame{Data: raw, Direction: model.DirectionOutbound})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(decision.Actions) != 1 || decision.Actions[0].Kind != model.ActionPass {
		t.Fatalf("ожидали pass, получили %+v", decision.Actions)
	}
}

func TestDecideIgnoresInbound(t *testing.T) {
	_, frame := buildFrame(t)
	frame.Direction = model.DirectionInbound

	decider := desync.Decider{Config: model.DefaultConfig()}
	decision, err := decider.Decide(frame)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(decision.Actions) != 1 || decision.Actions[0].Kind != model.ActionPass {
		t.Fatalf("входящие не должны разрезаться: %+v", decision.Actions)
	}
}
