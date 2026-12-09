package packet

import (
	"encoding/binary"
	"errors"
)

// FixChecksums пересчитывает контрольные суммы IP (IPv4) и TCP/UDP.
//
// Вызывается после любой правки байтов: TTL и длина входят в контрольную
// сумму IPv4, а псевдозаголовок TCP/UDP — ещё и адреса с длиной.
func FixChecksums(raw []byte) error {
	if len(raw) < 20 {
		return ErrShort
	}

	switch raw[0] >> 4 {
	case 4:
		headerLength := int(raw[0]&0x0f) * 4
		if headerLength < 20 || headerLength > len(raw) {
			return ErrShort
		}
		raw[10] = 0
		raw[11] = 0
		binary.BigEndian.PutUint16(raw[10:12], ^sum16(raw[:headerLength]))

		protocol := raw[9]
		switch protocol {
		case ProtocolTCP:
			if headerLength+20 > len(raw) {
				return ErrShort
			}
			segment := raw[headerLength:]
			tcpOffset := 16
			segment[tcpOffset], segment[tcpOffset+1] = 0, 0
			pseudo := ipv4PseudoHeader(raw[12:16], raw[16:20], protocol, len(segment))
			binary.BigEndian.PutUint16(segment[tcpOffset:tcpOffset+2], ^sum16(pseudo, segment))
		case ProtocolUDP:
			if headerLength+8 > len(raw) {
				return ErrShort
			}
			segment := raw[headerLength:]
			segment[6], segment[7] = 0, 0
			pseudo := ipv4PseudoHeader(raw[12:16], raw[16:20], protocol, len(segment))
			binary.BigEndian.PutUint16(segment[6:8], ^sum16(pseudo, segment))
		}
	case 6:
		if len(raw) < 40 {
			return ErrShort
		}
		protocol := raw[6]
		segment := raw[40:]
		switch protocol {
		case ProtocolTCP:
			if len(segment) < 20 {
				return ErrShort
			}
			segment[16], segment[17] = 0, 0
			pseudo := ipv6PseudoHeader(raw[8:24], raw[24:40], protocol, len(segment))
			binary.BigEndian.PutUint16(segment[16:18], ^sum16(pseudo, segment))
		case ProtocolUDP:
			if len(segment) < 8 {
				return ErrShort
			}
			segment[6], segment[7] = 0, 0
			pseudo := ipv6PseudoHeader(raw[8:24], raw[24:40], protocol, len(segment))
			binary.BigEndian.PutUint16(segment[6:8], ^sum16(pseudo, segment))
		}
	default:
		return ErrNotIP
	}

	return nil
}

// ValidateChecksums проверяет, что суммы корректны (используется в тестах).
func ValidateChecksums(raw []byte) error {
	if len(raw) < 20 {
		return ErrShort
	}

	switch raw[0] >> 4 {
	case 4:
		headerLength := int(raw[0]&0x0f) * 4
		if sum16(raw[:headerLength]) != 0xffff {
			return errors.New("packet: неверная контрольная сумма IP")
		}
		segment := raw[headerLength:]
		switch raw[9] {
		case ProtocolTCP:
			pseudo := ipv4PseudoHeader(raw[12:16], raw[16:20], ProtocolTCP, len(segment))
			if sum16(pseudo, segment) != 0xffff {
				return errors.New("packet: неверная контрольная сумма TCP")
			}
		case ProtocolUDP:
			pseudo := ipv4PseudoHeader(raw[12:16], raw[16:20], ProtocolUDP, len(segment))
			if sum16(pseudo, segment) != 0xffff {
				return errors.New("packet: неверная контрольная сумма UDP")
			}
		}
	case 6:
		segment := raw[40:]
		switch raw[6] {
		case ProtocolTCP:
			pseudo := ipv6PseudoHeader(raw[8:24], raw[24:40], ProtocolTCP, len(segment))
			if sum16(pseudo, segment) != 0xffff {
				return errors.New("packet: неверная контрольная сумма TCP")
			}
		case ProtocolUDP:
			pseudo := ipv6PseudoHeader(raw[8:24], raw[24:40], ProtocolUDP, len(segment))
			if sum16(pseudo, segment) != 0xffff {
				return errors.New("packet: неверная контрольная сумма UDP")
			}
		}
	}

	return nil
}

func sum16(parts ...[]byte) uint16 {
	var sum uint32
	for _, part := range parts {
		for i := 0; i+1 < len(part); i += 2 {
			sum += uint32(part[i])<<8 | uint32(part[i+1])
		}
		if len(part)%2 == 1 {
			sum += uint32(part[len(part)-1]) << 8
		}
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return uint16(sum)
}

func ipv4PseudoHeader(src, dst []byte, protocol byte, length int) []byte {
	pseudo := make([]byte, 12)
	copy(pseudo[0:4], src)
	copy(pseudo[4:8], dst)
	pseudo[9] = protocol
	binary.BigEndian.PutUint16(pseudo[10:12], uint16(length))
	return pseudo
}

func ipv6PseudoHeader(src, dst []byte, protocol byte, length int) []byte {
	pseudo := make([]byte, 40)
	copy(pseudo[0:16], src)
	copy(pseudo[16:32], dst)
	binary.BigEndian.PutUint32(pseudo[32:36], uint32(length))
	pseudo[39] = protocol
	return pseudo
}
