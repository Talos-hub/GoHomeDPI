package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	// ErrNotClientHello означает, что данные не являются TLS-записью с ClientHello.
	ErrNotClientHello = errors.New("protocol: это не TLS ClientHello")
	// ErrIncomplete означает, что сообщение обрезано (например, разрез на границе записи).
	ErrIncomplete = errors.New("protocol: сообщение неполное")
)

const (
	recordTypeHandshake      = 22
	handshakeTypeClientHello = 1
	extensionServerName      = 0
)

// ClientHello — разобранное начало TLS-сессии.
type ClientHello struct {
	// RecordLength — длина записи из её заголовка.
	RecordLength int
	// PayloadLength — сколько байт TLS-потока реально пришло.
	PayloadLength int
	// SNI — имя хоста из расширения server_name (может быть пустым для IP).
	SNI string
	// SNIOffset — смещение первого байта SNI от начала payload.
	SNIOffset int
}

// ParseClientHello разбирает TLS-запись, лежащую в начале payload.
//
// Поддерживается ClientHello, целиком помещающийся в одну запись: этого
// достаточно для стратегии разреза, которая принимает решение по первым байтам
// потока. Разрезанный между записями ClientHello вернёт ErrIncomplete.
func ParseClientHello(payload []byte) (*ClientHello, error) {
	if len(payload) < 5 {
		return nil, ErrIncomplete
	}
	if payload[0] != recordTypeHandshake {
		return nil, ErrNotClientHello
	}
	recordLength := int(binary.BigEndian.Uint16(payload[3:5]))
	if recordLength < 4 {
		return nil, ErrNotClientHello
	}
	if 5+recordLength > len(payload) {
		return nil, ErrIncomplete
	}

	handshake := payload[5 : 5+recordLength]
	if handshake[0] != handshakeTypeClientHello {
		return nil, ErrNotClientHello
	}
	handshakeLength := int(handshake[1])<<16 | int(handshake[2])<<8 | int(handshake[3])
	if 4+handshakeLength > len(handshake) {
		return nil, ErrIncomplete
	}
	body := handshake[4 : 4+handshakeLength]

	result := &ClientHello{
		RecordLength:  recordLength,
		PayloadLength: len(payload),
	}

	i := 0
	if len(body) < 2+32+1 {
		return nil, ErrIncomplete
	}
	i += 2  // legacy_version
	i += 32 // random

	sessionIDLength := int(body[i])
	i++
	if i+sessionIDLength > len(body) {
		return nil, ErrIncomplete
	}
	i += sessionIDLength

	if i+2 > len(body) {
		return nil, ErrIncomplete
	}
	suitesLength := int(binary.BigEndian.Uint16(body[i:]))
	i += 2
	if i+suitesLength > len(body) {
		return nil, ErrIncomplete
	}
	i += suitesLength

	if i >= len(body) {
		return nil, ErrIncomplete
	}
	compressionLength := int(body[i])
	i++
	if i+compressionLength > len(body) {
		return nil, ErrIncomplete
	}
	i += compressionLength

	// Клиент без расширений — валиден, но SNI в нём нет.
	if i == len(body) {
		return result, nil
	}
	if i+2 > len(body) {
		return nil, ErrIncomplete
	}
	extensionsLength := int(binary.BigEndian.Uint16(body[i:]))
	i += 2
	if i+extensionsLength > len(body) {
		return nil, ErrIncomplete
	}
	extensionsEnd := i + extensionsLength

	for i+4 <= extensionsEnd {
		extensionType := binary.BigEndian.Uint16(body[i:])
		length := int(binary.BigEndian.Uint16(body[i+2:]))
		i += 4
		if i+length > extensionsEnd {
			return nil, ErrIncomplete
		}
		if extensionType == extensionServerName {
			sni, nameOffset, err := parseServerName(body[i : i+length])
			if err != nil {
				return nil, err
			}
			if sni != "" {
				result.SNI = sni
				// 5 — заголовок записи, 4 — заголовок handshake.
				result.SNIOffset = 5 + 4 + i + nameOffset
				return result, nil
			}
		}
		i += length
	}

	return result, nil
}

// IsClientHello — быстрая проверка без полного разбора.
func IsClientHello(payload []byte) bool {
	return len(payload) >= 6 &&
		payload[0] == recordTypeHandshake &&
		payload[5] == handshakeTypeClientHello
}

// parseServerName разбирает расширение server_name и возвращает имя хоста
// вместе со смещением первого байта имени внутри расширения.
func parseServerName(extension []byte) (string, int, error) {
	if len(extension) < 2 {
		return "", 0, ErrIncomplete
	}
	listLength := int(binary.BigEndian.Uint16(extension))
	if listLength == 0 || 2+listLength > len(extension) {
		return "", 0, ErrIncomplete
	}

	position := 2
	end := 2 + listLength
	for position+3 <= end {
		nameType := extension[position]
		nameLength := int(binary.BigEndian.Uint16(extension[position+1:]))
		position += 3
		if position+nameLength > end {
			return "", 0, ErrIncomplete
		}
		if nameType == 0 {
			return string(extension[position : position+nameLength]), position, nil
		}
		position += nameLength
	}

	return "", 0, nil
}

// Snippet возвращает человекочитаемое описание разбора для логов.
func (c *ClientHello) String() string {
	return fmt.Sprintf("ClientHello{sni=%q, offset=%d, record=%d, payload=%d}",
		c.SNI, c.SNIOffset, c.RecordLength, c.PayloadLength)
}

// ReplaceSNI возвращает копию ClientHello с другим именем хоста.
//
// Длина имени обязана совпадать: иначе поедут длины TLS-записи и handshake,
// а такой пакет уже не является копией исходного потока (для фейка это важно —
// он должен выглядеть правдоподобно, но не обязан совпадать по длине с
// настоящим пакетом; ограничение оставлено сознательно, чтобы не пересчитывать
// все длины вложенных структур).
func ReplaceSNI(payload []byte, replacement string) ([]byte, error) {
	hello, err := ParseClientHello(payload)
	if err != nil {
		return nil, err
	}
	if hello.SNI == "" {
		return nil, errors.New("protocol: в ClientHello нет SNI")
	}
	if len(replacement) != len(hello.SNI) {
		return nil, fmt.Errorf("protocol: замена длиной %d не совпадает с SNI длиной %d",
			len(replacement), len(hello.SNI))
	}

	result := make([]byte, len(payload))
	copy(result, payload)
	copy(result[hello.SNIOffset:hello.SNIOffset+len(replacement)], replacement)
	return result, nil
}
