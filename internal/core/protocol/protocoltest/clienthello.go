// Package protocoltest собирает тестовые TLS-сообщения.
//
// Пакет используется только в тестах, но вынесен отдельно, чтобы им могли
// пользоваться разные пакеты (protocol, strategy, testdpi) без дублирования.
package protocoltest

import "encoding/binary"

// BuildClientHello собирает минимальный корректный TLS 1.3 ClientHello
// с единственным расширением server_name.
//
// Возвращает TLS-запись целиком (payload TCP) и смещение первого байта имени
// хоста от начала записи.
func BuildClientHello(sni string) ([]byte, int) {
	nameList := make([]byte, 0, 3+len(sni))
	nameList = append(nameList, 0) // host_name
	nameList = binary.BigEndian.AppendUint16(nameList, uint16(len(sni)))
	nameList = append(nameList, sni...)

	serverName := make([]byte, 0, 5+len(nameList))
	serverName = binary.BigEndian.AppendUint16(serverName, uint16(len(nameList)))
	serverName = append(serverName, nameList...)

	extensions := make([]byte, 0, 4+len(serverName))
	extensions = binary.BigEndian.AppendUint16(extensions, 0) // server_name
	extensions = binary.BigEndian.AppendUint16(extensions, uint16(len(serverName)))
	extensions = append(extensions, serverName...)

	body := make([]byte, 0, 64+len(extensions))
	body = append(body, 0x03, 0x03)          // legacy_version
	body = append(body, make([]byte, 32)...) // random
	body = append(body, 0)                   // session_id length
	body = binary.BigEndian.AppendUint16(body, 4)
	body = append(body, 0x13, 0x01, 0x13, 0x02) // cipher suites
	body = append(body, 1, 0)                   // compression methods
	body = binary.BigEndian.AppendUint16(body, uint16(len(extensions)))
	body = append(body, extensions...)

	handshake := make([]byte, 0, 4+len(body))
	handshake = append(handshake, 1) // client_hello
	handshake = append(handshake, byte(len(body)>>16), byte(len(body)>>8), byte(len(body)))
	handshake = append(handshake, body...)

	payload := make([]byte, 0, 5+len(handshake))
	payload = append(payload, 22, 0x03, 0x01)
	payload = binary.BigEndian.AppendUint16(payload, uint16(len(handshake)))
	payload = append(payload, handshake...)

	offset := 5 + // заголовок записи
		4 + // заголовок handshake
		2 + 32 + // version, random
		1 + // длина session_id
		2 + 4 + // длина и содержимое cipher suites
		1 + 1 + // длина и содержимое compression methods
		2 + // длина расширений
		2 + 2 + // тип и длина расширения
		2 + // длина списка server_name
		1 + 2 // тип имени и длина имени

	return payload, offset
}
