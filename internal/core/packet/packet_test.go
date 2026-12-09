package packet_test

import (
	"encoding/binary"
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
)

func buildIPv4TCP(t *testing.T, payload []byte, seq uint32) []byte {
	t.Helper()

	ip := make([]byte, 20)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(40+len(payload)))
	ip[8] = 64
	ip[9] = packet.ProtocolTCP
	copy(ip[12:16], []byte{10, 0, 0, 2})
	copy(ip[16:20], []byte{142, 250, 0, 1})

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], 50000)
	binary.BigEndian.PutUint16(tcp[2:4], 443)
	binary.BigEndian.PutUint32(tcp[4:8], seq)
	tcp[12] = 5 << 4
	tcp[13] = 0x18

	frame := make([]byte, 0, 40+len(payload))
	frame = append(frame, ip...)
	frame = append(frame, tcp...)
	frame = append(frame, payload...)

	if err := packet.FixChecksums(frame); err != nil {
		t.Fatalf("FixChecksums: %v", err)
	}
	return frame
}

func TestParseIPv4TCP(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("www.youtube.com")
	frame := buildIPv4TCP(t, hello, 1000)

	parsed, err := packet.Parse(frame)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if parsed.Src.String() != "10.0.0.2" || parsed.Dst.String() != "142.250.0.1" {
		t.Fatalf("адреса: %s -> %s", parsed.Src, parsed.Dst)
	}
	if parsed.SrcPort != 50000 || parsed.DstPort != 443 {
		t.Fatalf("порты: %d -> %d", parsed.SrcPort, parsed.DstPort)
	}
	if parsed.TCPSeq != 1000 {
		t.Fatalf("seq = %d", parsed.TCPSeq)
	}
	if len(parsed.Payload) != len(hello) {
		t.Fatalf("payload = %d байт, ожидали %d", len(parsed.Payload), len(hello))
	}
	if err := packet.ValidateChecksums(frame); err != nil {
		t.Fatalf("контрольные суммы: %v", err)
	}
}

func TestSplitTCPPreservesStream(t *testing.T) {
	hello, sniOffset := protocoltest.BuildClientHello("www.youtube.com")
	frame := buildIPv4TCP(t, hello, 5000)

	parsed, err := packet.Parse(frame)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	splitAt := sniOffset + 3
	frames, err := parsed.SplitTCP([]packet.Range{{Start: 0, End: splitAt}, {Start: splitAt, End: len(hello)}})
	if err != nil {
		t.Fatalf("SplitTCP: %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("ожидали 2 сегмента, получили %d", len(frames))
	}

	first, err := packet.Parse(frames[0])
	if err != nil {
		t.Fatalf("Parse первого: %v", err)
	}
	second, err := packet.Parse(frames[1])
	if err != nil {
		t.Fatalf("Parse второго: %v", err)
	}

	if first.TCPSeq != 5000 {
		t.Fatalf("seq первого = %d", first.TCPSeq)
	}
	if second.TCPSeq != 5000+uint32(splitAt) {
		t.Fatalf("seq второго = %d, ожидали %d", second.TCPSeq, 5000+splitAt)
	}

	reassembled := append(append([]byte{}, first.Payload...), second.Payload...)
	if string(reassembled) != string(hello) {
		t.Fatal("при склейке сегментов поток не совпал с исходным")
	}
	for index, frame := range frames {
		if err := packet.ValidateChecksums(frame); err != nil {
			t.Fatalf("сегмент %d: %v", index, err)
		}
	}
}

func TestWithTTL(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("youtube.com")
	frame := buildIPv4TCP(t, hello, 1)

	parsed, err := packet.Parse(frame)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	fake := parsed.WithTTL(8)
	if fake == nil {
		t.Fatal("WithTTL вернул nil")
	}
	fakeParsed, err := packet.Parse(fake)
	if err != nil {
		t.Fatalf("Parse fake: %v", err)
	}
	if fakeParsed.TTL != 8 {
		t.Fatalf("TTL = %d", fakeParsed.TTL)
	}
	if err := packet.ValidateChecksums(fake); err != nil {
		t.Fatalf("контрольные суммы fake: %v", err)
	}
}

func TestReplacePayload(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("youtube.com")
	frame := buildIPv4TCP(t, hello, 7)

	parsed, err := packet.Parse(frame)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	decoy := make([]byte, len(hello))
	copy(decoy, hello)
	for index := len(decoy) - 4; index < len(decoy); index++ {
		decoy[index] ^= 0x01
	}

	replaced, err := parsed.ReplacePayload(decoy)
	if err != nil {
		t.Fatalf("ReplacePayload: %v", err)
	}
	replacedParsed, err := packet.Parse(replaced)
	if err != nil {
		t.Fatalf("Parse заменённого: %v", err)
	}
	if string(replacedParsed.Payload) != string(decoy) {
		t.Fatal("нагрузка не заменилась")
	}
	if err := packet.ValidateChecksums(replaced); err != nil {
		t.Fatalf("контрольные суммы: %v", err)
	}
}

func TestValidateChecksumsDetectsCorruption(t *testing.T) {
	hello, _ := protocoltest.BuildClientHello("youtube.com")
	frame := buildIPv4TCP(t, hello, 3)
	frame[8] = 1 // правим TTL, не пересчитывая сумму

	if err := packet.ValidateChecksums(frame); err == nil {
		t.Fatal("ожидали ошибку контрольной суммы")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := packet.Parse([]byte{0x00}); err == nil {
		t.Fatal("ожидали ошибку")
	}
	if _, err := packet.Parse(make([]byte, 10)); err == nil {
		t.Fatal("ожидали ошибку")
	}
}
