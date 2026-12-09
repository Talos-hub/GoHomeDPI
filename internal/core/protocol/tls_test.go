package protocol_test

import (
	"errors"
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
)

func TestParseClientHello(t *testing.T) {
	payload, offset := protocoltest.BuildClientHello("www.youtube.com")

	hello, err := protocol.ParseClientHello(payload)
	if err != nil {
		t.Fatalf("ParseClientHello: %v", err)
	}
	if hello.SNI != "www.youtube.com" {
		t.Fatalf("SNI = %q, хотим %q", hello.SNI, "www.youtube.com")
	}
	if hello.SNIOffset != offset {
		t.Fatalf("SNIOffset = %d, хотим %d", hello.SNIOffset, offset)
	}
	if hello.PayloadLength != len(payload) {
		t.Fatalf("PayloadLength = %d, хотим %d", hello.PayloadLength, len(payload))
	}
}

func TestParseClientHelloRejectsNonTLS(t *testing.T) {
	if _, err := protocol.ParseClientHello([]byte("GET / HTTP/1.1\r\n")); !errors.Is(err, protocol.ErrNotClientHello) {
		t.Fatalf("ожидали ErrNotClientHello, получили %v", err)
	}
}

func TestParseClientHelloRejectsTruncated(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("youtube.com")
	truncated := payload[:len(payload)-5]

	if _, err := protocol.ParseClientHello(truncated); !errors.Is(err, protocol.ErrIncomplete) {
		t.Fatalf("ожидали ErrIncomplete, получили %v", err)
	}
}

func TestIsClientHello(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("youtube.com")

	if !protocol.IsClientHello(payload) {
		t.Fatal("IsClientHello = false для корректного ClientHello")
	}
	if protocol.IsClientHello(payload[:4]) {
		t.Fatal("IsClientHello = true для обрезанных данных")
	}
}
