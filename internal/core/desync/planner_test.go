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

func TestDecideSplitsClientHelloAndFakes(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	raw, err := packettest.BuildIPv4TCP(hello, 1000)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	decider := desync.Decider{Config: model.DefaultConfig()}
	actions, err := decider.Decide(model.Frame{Data: raw, Direction: model.DirectionOutbound})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(actions) < 3 {
		t.Fatalf("ожидали drop + fake + сегменты, получили %d действий", len(actions))
	}
	if actions[0].Kind != model.ActionDrop {
		t.Fatalf("первое действие %v, ожидали drop", actions[0].Kind)
	}

	var (
		reassembled []byte
		fakeSNI     string
		segments    int
	)

	for _, action := range actions[1:] {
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
	if string(reassembled) != string(hello) {
		t.Fatal("склейка сегментов не совпала с исходным ClientHello")
	}
	if fakeSNI == "" || fakeSNI == "www.youtube.com" {
		t.Fatalf("фейк должен нести другой SNI, получили %q", fakeSNI)
	}
}

func TestDecidePassesNonClientHello(t *testing.T) {
	raw, err := packettest.BuildIPv4TCP([]byte("GET / HTTP/1.1\r\n"), 1)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	decider := desync.Decider{Config: model.DefaultConfig()}
	actions, err := decider.Decide(model.Frame{Data: raw, Direction: model.DirectionOutbound})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(actions) != 1 || actions[0].Kind != model.ActionPass {
		t.Fatalf("ожидали pass, получили %+v", actions)
	}
}

func TestDecideIgnoresInbound(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("youtube.com")
	raw, err := packettest.BuildIPv4TCP(hello, 1)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	decider := desync.Decider{Config: model.DefaultConfig()}
	actions, err := decider.Decide(model.Frame{Data: raw, Direction: model.DirectionInbound})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(actions) != 1 || actions[0].Kind != model.ActionPass {
		t.Fatalf("входящие не должны разрезаться: %+v", actions)
	}
}
