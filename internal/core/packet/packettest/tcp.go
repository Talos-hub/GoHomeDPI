// Package packettest собирает синтетические IP-пакеты для тестов.
package packettest

import (
	"encoding/binary"

	"github.com/Talos-hub/GoHomeDPI/internal/core/packet"
)

// BuildIPv4TCP собирает IPv4+TCP пакет с заданной полезной нагрузкой.
func BuildIPv4TCP(payload []byte, seq uint32) ([]byte, error) {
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
	tcp[13] = 0x18 // PSH|ACK

	frame := make([]byte, 0, 40+len(payload))
	frame = append(frame, ip...)
	frame = append(frame, tcp...)
	frame = append(frame, payload...)

	if err := packet.FixChecksums(frame); err != nil {
		return nil, err
	}
	return frame, nil
}
