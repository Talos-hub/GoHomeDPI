// Package packet разбирает IP-пакеты и собирает их заново.
//
// Ядро не работает с сетью напрямую: на вход приходят байты, на выходе —
// новые байты. Это позволяет тестировать разрезание ClientHello на обычных
// юнит-тестах, без драйвера и живого трафика.
package packet

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Протоколы L4, которые нас интересуют.
const (
	ProtocolTCP = 6
	ProtocolUDP = 17
)

var (
	// ErrShort — пакет обрезан.
	ErrShort = errors.New("packet: пакет короче заголовков")
	// ErrNotIP — это не IPv4/IPv6.
	ErrNotIP = errors.New("packet: не IP-пакет")
	// ErrNotTCP — протокол не TCP.
	ErrNotTCP = errors.New("packet: не TCP-сегмент")
	// ErrNotUDP — протокол не UDP.
	ErrNotUDP = errors.New("packet: не UDP-датаграмма")
	// ErrUnsupported — корректный, но не поддерживаемый вариант.
	ErrUnsupported = errors.New("packet: неподдерживаемый вариант пакета")
)

// Address — IPv4 (первые 4 байта) или IPv6 адрес.
type Address [16]byte

// String возвращает текстовое представление для ключей потоков и логов.
func (a Address) String() string {
	if a[4] == 0 && a[5] == 0 && a[6] == 0 && a[7] == 0 &&
		a[8] == 0 && a[9] == 0 && a[10] == 0 && a[11] == 0 &&
		a[12] == 0 && a[13] == 0 && a[14] == 0 && a[15] == 0 {
		return fmt.Sprintf("%d.%d.%d.%d", a[0], a[1], a[2], a[3])
	}
	return fmt.Sprintf("%x:%x:%x:%x:%x:%x:%x:%x",
		binary.BigEndian.Uint16(a[0:2]), binary.BigEndian.Uint16(a[2:4]),
		binary.BigEndian.Uint16(a[4:6]), binary.BigEndian.Uint16(a[6:8]),
		binary.BigEndian.Uint16(a[8:10]), binary.BigEndian.Uint16(a[10:12]),
		binary.BigEndian.Uint16(a[12:14]), binary.BigEndian.Uint16(a[14:16]))
}

// Packet — разобранный IP-пакет. Payload — срез в Raw.
type Packet struct {
	Raw  []byte
	IPv6 bool

	Protocol uint8
	Src      Address
	Dst      Address
	TTL      uint8

	// L4HeaderLength — длина заголовка TCP/UDP.
	L4HeaderLength int
	// PayloadOffset — смещение полезной нагрузки от начала Raw.
	PayloadOffset int
	Payload       []byte

	SrcPort  uint16
	DstPort  uint16
	TCPSeq   uint32
	TCPAck   uint32
	TCPFlags uint8
}

// IsTCP сообщает, что пакет содержит TCP-сегмент.
func (p *Packet) IsTCP() bool { return p.Protocol == ProtocolTCP }

// IsUDP сообщает, что пакет содержит UDP-датаграмму.
func (p *Packet) IsUDP() bool { return p.Protocol == ProtocolUDP }

// Parse разбирает IPv4 или IPv6 пакет.
func Parse(raw []byte) (*Packet, error) {
	if len(raw) < 1 {
		return nil, ErrShort
	}

	version := raw[0] >> 4
	switch version {
	case 4:
		return parseIPv4(raw)
	case 6:
		return parseIPv6(raw)
	default:
		return nil, ErrNotIP
	}
}

func parseIPv4(raw []byte) (*Packet, error) {
	if len(raw) < 20 {
		return nil, ErrShort
	}

	headerLength := int(raw[0]&0x0f) * 4
	if headerLength < 20 || headerLength > len(raw) {
		return nil, ErrShort
	}
	totalLength := int(binary.BigEndian.Uint16(raw[2:4]))
	if totalLength < headerLength || totalLength > len(raw) {
		return nil, ErrShort
	}

	p := &Packet{
		Raw:            raw[:totalLength],
		Protocol:       raw[9],
		TTL:            raw[8],
		Src:            copyAddress(raw[12:16]),
		Dst:            copyAddress(raw[16:20]),
		L4HeaderLength: headerLength,
		PayloadOffset:  headerLength,
	}

	if err := p.parseTransport(); err != nil {
		return nil, err
	}
	return p, nil
}

func parseIPv6(raw []byte) (*Packet, error) {
	if len(raw) < 40 {
		return nil, ErrShort
	}

	payloadLength := int(binary.BigEndian.Uint16(raw[4:6]))
	if 40+payloadLength > len(raw) {
		return nil, ErrShort
	}

	p := &Packet{
		Raw:            raw[:40+payloadLength],
		IPv6:           true,
		Protocol:       raw[6],
		TTL:            raw[7],
		Src:            copyAddress(raw[8:24]),
		Dst:            copyAddress(raw[24:40]),
		L4HeaderLength: 40,
		PayloadOffset:  40,
	}

	if p.Protocol != ProtocolTCP && p.Protocol != ProtocolUDP {
		return nil, ErrUnsupported
	}
	if err := p.parseTransport(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Packet) parseTransport() error {
	switch p.Protocol {
	case ProtocolTCP:
		return p.parseTCP()
	case ProtocolUDP:
		return p.parseUDP()
	default:
		return ErrUnsupported
	}
}

func (p *Packet) parseTCP() error {
	dataOffset := p.PayloadOffset
	if dataOffset+20 > len(p.Raw) {
		return ErrShort
	}

	headerLength := int(p.Raw[dataOffset+12]>>4) * 4
	if headerLength < 20 || dataOffset+headerLength > len(p.Raw) {
		return ErrShort
	}

	p.SrcPort = binary.BigEndian.Uint16(p.Raw[dataOffset : dataOffset+2])
	p.DstPort = binary.BigEndian.Uint16(p.Raw[dataOffset+2 : dataOffset+4])
	p.TCPSeq = binary.BigEndian.Uint32(p.Raw[dataOffset+4 : dataOffset+8])
	p.TCPAck = binary.BigEndian.Uint32(p.Raw[dataOffset+8 : dataOffset+12])
	p.TCPFlags = p.Raw[dataOffset+13]
	p.L4HeaderLength = headerLength
	p.PayloadOffset = dataOffset + headerLength
	p.Payload = p.Raw[p.PayloadOffset:]

	return nil
}

func (p *Packet) parseUDP() error {
	dataOffset := p.PayloadOffset
	if dataOffset+8 > len(p.Raw) {
		return ErrShort
	}

	length := int(binary.BigEndian.Uint16(p.Raw[dataOffset+4 : dataOffset+6]))
	if length < 8 || dataOffset+length > len(p.Raw) {
		return ErrShort
	}

	p.SrcPort = binary.BigEndian.Uint16(p.Raw[dataOffset : dataOffset+2])
	p.DstPort = binary.BigEndian.Uint16(p.Raw[dataOffset+2 : dataOffset+4])
	p.L4HeaderLength = 8
	p.PayloadOffset = dataOffset + 8
	p.Payload = p.Raw[p.PayloadOffset : dataOffset+length]

	return nil
}

// Range — диапазон payload [Start, End), уходящий отдельным сегментом.
type Range struct {
	Start int
	End   int
}

// SplitTCP собирает по одному пакету на каждый диапазон payload.
//
// Байты потока сохраняются: последовательность (seq) сдвигается на Start,
// поэтому сервер соберёт ту же самую полезную нагрузку из нескольких сегментов.
func (p *Packet) SplitTCP(ranges []Range) ([][]byte, error) {
	if !p.IsTCP() {
		return nil, ErrNotTCP
	}
	if len(ranges) == 0 {
		return nil, errors.New("packet: пустой список диапазонов")
	}

	frames := make([][]byte, 0, len(ranges))
	previous := 0
	for _, r := range ranges {
		if r.Start < 0 || r.End > len(p.Payload) || r.Start >= r.End {
			return nil, fmt.Errorf("packet: диапазон [%d, %d) вне payload длиной %d", r.Start, r.End, len(p.Payload))
		}
		if r.Start < previous {
			return nil, errors.New("packet: диапазоны должны идти по возрастанию")
		}
		previous = r.End

		frame, err := p.slicePayload(r.Start, r.End)
		if err != nil {
			return nil, err
		}
		frames = append(frames, frame)
	}

	return frames, nil
}

// slicePayload копирует пакет, оставляя только payload[start:end].
func (p *Packet) slicePayload(start, end int) ([]byte, error) {
	headerBytes := p.PayloadOffset
	payloadLength := end - start
	totalLength := headerBytes + payloadLength

	frame := make([]byte, totalLength)
	copy(frame, p.Raw[:headerBytes])
	copy(frame[headerBytes:], p.Payload[start:end])

	if p.IPv6 {
		binary.BigEndian.PutUint16(frame[4:6], uint16(p.L4HeaderLength+payloadLength))
	} else {
		binary.BigEndian.PutUint16(frame[2:4], uint16(totalLength))
	}

	tcpOffset := p.PayloadOffset - p.L4HeaderLength
	binary.BigEndian.PutUint32(frame[tcpOffset+4:tcpOffset+8], p.TCPSeq+uint32(start))

	if err := FixChecksums(frame); err != nil {
		return nil, err
	}
	return frame, nil
}

// WithTTL возвращает копию пакета с другим TTL/hop limit.
func (p *Packet) WithTTL(ttl uint8) []byte {
	frame := make([]byte, len(p.Raw))
	copy(frame, p.Raw)
	if p.IPv6 {
		frame[7] = ttl
	} else {
		frame[8] = ttl
	}
	if err := FixChecksums(frame); err != nil {
		return nil
	}
	return frame
}

// ReplacePayload возвращает копию пакета с новой полезной нагрузкой той же длины.
func (p *Packet) ReplacePayload(payload []byte) ([]byte, error) {
	if len(payload) != len(p.Payload) {
		return nil, fmt.Errorf("packet: новая нагрузка %d байт, ожидалась %d", len(payload), len(p.Payload))
	}

	frame := make([]byte, len(p.Raw))
	copy(frame, p.Raw)
	copy(frame[p.PayloadOffset:], payload)
	if err := FixChecksums(frame); err != nil {
		return nil, err
	}
	return frame, nil
}

func copyAddress(raw []byte) Address {
	var address Address
	copy(address[:], raw)
	return address
}
