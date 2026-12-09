// Package model содержит чистые типы данных, общие для ядра и портов.
//
// Пакет не зависит ни от чего, кроме стандартной библиотеки: это позволяет
// тестировать ядро без драйверов, сети и файловой системы.
package model

import (
	"time"
)

// CurrentConfigVersion — версия схемы конфигурации, которую понимает бинарник.
const CurrentConfigVersion = 1

// Direction — направление пакета относительно машины.
type Direction uint8

const (
	// DirectionInbound — пакет входит на машину.
	DirectionInbound Direction = iota
	// DirectionOutbound — пакет уходит с машины.
	DirectionOutbound
)

func (d Direction) String() string {
	if d == DirectionOutbound {
		return "outbound"
	}
	return "inbound"
}

// Frame — сырой IP-пакет вместе с метаданными перехвата.
type Frame struct {
	Data      []byte
	Direction Direction
	// Injected помечает пакеты, которые выпустила сама утилита: их нельзя
	// перехватывать повторно, иначе получится петля.
	Injected bool
	// Addr — непрозрачный для ядра адрес перехвата: ядро его не читает,
	// адаптер кладёт сюда всё, что нужно для отправки пакета обратно.
	Addr      any
	Timestamp time.Time
}

// ActionKind — что ядро решило сделать с пойманным пакетом.
type ActionKind uint8

const (
	// ActionPass — пропустить пакет без изменений.
	ActionPass ActionKind = iota
	// ActionDrop — отбросить пакет.
	ActionDrop
	// ActionInject — отправить подготовленный кадр (возможно, с задержкой).
	ActionInject
)

func (a ActionKind) String() string {
	switch a {
	case ActionPass:
		return "pass"
	case ActionDrop:
		return "drop"
	case ActionInject:
		return "inject"
	default:
		return "unknown"
	}
}

// Action — одно решение ядра по одному кадру.
type Action struct {
	Kind  ActionKind
	Frame *Frame
	// Delay задаёт паузу перед отправкой инжектированного кадра.
	Delay time.Duration
}

// Config — конфигурация утилиты.
type Config struct {
	Version  int            `json:"version"`
	Log      LogConfig      `json:"log"`
	Defaults StrategyConfig `json:"defaults"`
	Profiles []Profile      `json:"profiles"`
	Hosts    []HostRule     `json:"hosts"`
	QUIC     QUICConfig     `json:"quic"`
	Autottl  AutottlConfig  `json:"autottl"`
}

// LogConfig описывает, куда и как писать логи.
type LogConfig struct {
	// Dir пустой — каталог вычисляется рядом с конфигом (подкаталог log).
	Dir        string `json:"dir"`
	Level      string `json:"level"`
	MaxAgeDays int    `json:"max_age_days"`
}

// StrategyConfig — параметры десинхронизации одного профиля.
type StrategyConfig struct {
	// TTL — TTL фейковых пакетов; 0 означает «подобрать автоматически».
	TTL int `json:"ttl"`
	// SplitPos — позиции разреза ClientHello относительно начала payload.
	SplitPos []int `json:"split_pos"`
	// Fooling — приёмы, из-за которых фейк не доходит до сервера.
	Fooling []string `json:"fooling"`
	// Repeats — сколько раз повторять инжект.
	Repeats int `json:"repeats"`
}

// Profile — именованный набор стратегий, привязанный к хостам.
type Profile struct {
	Name     string         `json:"name"`
	Strategy StrategyConfig `json:"strategy"`
	Hosts    []string       `json:"hosts"`
}

// HostRule привязывает хост к профилю по имени.
type HostRule struct {
	Host    string `json:"host"`
	Profile string `json:"profile"`
}

// QUICConfig описывает гибридную обработку UDP/443.
type QUICConfig struct {
	// Mode: auto, frag, block, off.
	Mode string `json:"mode"`
	// ProbeWindowMS — сколько ждать ответа сервера, прежде чем признать
	// фрагментацию неудачной.
	ProbeWindowMS int `json:"probe_window_ms"`
	// StickyTTLMin — сколько минут держать решение «блокировать» для хоста.
	StickyTTLMin int `json:"sticky_ttl_min"`
}

// AutottlConfig описывает подбор TTL до DPI.
type AutottlConfig struct {
	Enabled bool `json:"enabled"`
	Min     int  `json:"min"`
	Max     int  `json:"max"`
}

// CheckTarget — что именно проверяем.
type CheckTarget struct {
	URL string `json:"url"`
}

// CheckResult — результат одной проверки доступности.
type CheckResult struct {
	Target     string   `json:"target"`
	Resolved   []string `json:"resolved,omitempty"`
	ConnectMS  int64    `json:"connect_ms"`
	TLSMS      int64    `json:"tls_ms"`
	TTFBMS     int64    `json:"ttfb_ms"`
	TotalMS    int64    `json:"total_ms"`
	StatusCode int      `json:"status_code,omitempty"`
	OK         bool     `json:"ok"`
	Err        string   `json:"error,omitempty"`
}
