package testdpi_test

import (
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/desync"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet/packettest"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
	"github.com/Talos-hub/GoHomeDPI/internal/testdpi"
)

func TestSplitHidesSNIFromDPIWithoutReassembly(t *testing.T) {
	payload, sniOffset := protocoltest.BuildClientHello("www.youtube.com")
	splitAt := sniOffset + 3

	withoutReassembly := testdpi.New(false)
	first := withoutReassembly.Feed("flow", 1000, payload[:splitAt])
	if first.SNI != "" {
		t.Fatalf("DPI без reassembly увидел SNI в первом сегменте: %q", first.SNI)
	}
	second := withoutReassembly.Feed("flow", 1000+uint32(splitAt), payload[splitAt:])
	if second.SNI != "" {
		t.Fatalf("DPI без reassembly собрал SNI из второго сегмента: %q", second.SNI)
	}
}

func TestSplitFailsAgainstDPIWithReassembly(t *testing.T) {
	payload, sniOffset := protocoltest.BuildClientHello("www.youtube.com")
	splitAt := sniOffset + 3

	withReassembly := testdpi.New(true)
	withReassembly.Feed("flow", 1000, payload[:splitAt])
	result := withReassembly.Feed("flow", 1000+uint32(splitAt), payload[splitAt:])

	if result.SNI != "www.youtube.com" {
		t.Fatalf("DPI с reassembly должен собрать SNI, получили %q", result.SNI)
	}
}

func TestWholePacketIsVisible(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("youtube.com")

	for _, reassembly := range []bool{false, true} {
		result := testdpi.New(reassembly).Feed("flow", 1, payload)
		if result.SNI != "youtube.com" {
			t.Fatalf("reassembly=%v: SNI = %q", reassembly, result.SNI)
		}
	}
}

func TestPlannedSegmentsHideSNIFromSimpleDPI(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	raw, err := packettest.BuildIPv4TCP(hello, 1000)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	decision, err := (&desync.Decider{Config: model.DefaultConfig()}).Decide(
		model.Frame{Data: raw, Direction: model.DirectionOutbound})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	simulator := testdpi.New(false)
	firstPayload := true
	for _, action := range decision.Actions {
		if action.Kind != model.ActionInject || action.Frame == nil {
			continue
		}
		parsed, parseErr := packet.Parse(action.Frame.Data)
		if parseErr != nil {
			t.Fatalf("Parse: %v", parseErr)
		}
		if parsed.TTL == 8 {
			continue // фейк DPI разбирает отдельно, его проверяем в desync
		}
		result := simulator.Feed("flow", parsed.TCPSeq, parsed.Payload)
		if firstPayload {
			if result.SNI != "" {
				t.Fatalf("DPI увидел SNI в первом сегменте: %q", result.SNI)
			}
			firstPayload = false
		}
	}
}
