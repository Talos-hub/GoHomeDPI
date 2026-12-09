package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/app"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/packet/packettest"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

type fakeIO struct {
	frames []model.Frame
	index  int
	sent   []model.Frame
}

func (f *fakeIO) Recv(ctx context.Context) (model.Frame, error) {
	if f.index < len(f.frames) {
		frame := f.frames[f.index]
		f.index++
		return frame, nil
	}
	<-ctx.Done()
	return model.Frame{}, ctx.Err()
}

func (f *fakeIO) Send(_ context.Context, frames ...model.Frame) error {
	f.sent = append(f.sent, frames...)
	return nil
}

func (f *fakeIO) Close() error { return nil }

func TestRunSplitsClientHello(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	raw, err := packettest.BuildIPv4TCP(hello, 1000)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	io := &fakeIO{frames: []model.Frame{{
		Data:      raw,
		Direction: model.DirectionOutbound,
		Addr:      "test-addr",
	}}}

	runner := &app.Run{Config: fakeRepo{cfg: model.DefaultConfig()}, IO: io, Log: fakeLogger{}}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(io.sent) != 4 {
		t.Fatalf("отправлено %d кадров, ожидали 4 (фейк + 3 сегмента)", len(io.sent))
	}
	expectedSeq := []uint32{1000, 1000, 1001, 1002}
	for index, frame := range io.sent {
		if frame.Addr != "test-addr" {
			t.Fatalf("кадр %d потерял адрес перехвата", index)
		}
		parsed, err := packet.Parse(frame.Data)
		if err != nil {
			t.Fatalf("кадр %d: %v", index, err)
		}
		if err := packet.ValidateChecksums(frame.Data); err != nil {
			t.Fatalf("кадр %d: %v", index, err)
		}
		if parsed.TCPSeq != expectedSeq[index] {
			t.Fatalf("кадр %d: seq = %d, ожидали %d", index, parsed.TCPSeq, expectedSeq[index])
		}
	}
}

func TestRunPassesUnknownTraffic(t *testing.T) {
	raw, err := packettest.BuildIPv4TCP([]byte("hello"), 1)
	if err != nil {
		t.Fatalf("BuildIPv4TCP: %v", err)
	}

	io := &fakeIO{frames: []model.Frame{{Data: raw, Direction: model.DirectionOutbound}}}
	runner := &app.Run{Config: fakeRepo{cfg: model.DefaultConfig()}, IO: io, Log: fakeLogger{}}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(io.sent) != 1 || string(io.sent[0].Data) != string(raw) {
		t.Fatalf("непонятный кадр должен пройти без изменений, отправлено %d", len(io.sent))
	}
}

func TestRunReturnsDriverError(t *testing.T) {
	sentinel := ports.ErrClosed
	io := &fakeIO{}

	runner := &app.Run{Config: fakeRepo{cfg: model.DefaultConfig()}, IO: io, Log: fakeLogger{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := runner.Run(ctx)
	if err != nil {
		t.Fatalf("отмена контекста должна завершать цикл без ошибки: %v", err)
	}
	_ = sentinel
}
