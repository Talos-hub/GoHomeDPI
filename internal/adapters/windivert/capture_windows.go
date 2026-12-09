//go:build windows

// Package windivert — адаптер перехвата через WinDivert.
//
// Используется официальная WinDivert.dll (LGPL-3.0) через syscall: cgo не
// нужен, поэтому сборка идёт обычным go build. Рядом с бинарником должны
// лежать WinDivert.dll и WinDivert64.sys, а процесс должен быть запущен от
// имени администратора — иначе драйвер не загрузится.
package windivert

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// DefaultFilter — что перехватываем: исходящие TCP-сегменты на 443 с данными.
//
// not impostor отсекает пакеты, которые выпустили мы сами: без этого
// инжект вернулся бы в обработчик и получилась бы петля.
const DefaultFilter = "not impostor and (outbound and tcp.DstPort == 443 and tcp.PayloadLength > 0 or inbound and tcp.SrcPort == 443)"

const (
	layerNetwork = 0
	priorityNone = 0
	shutdownRecv = 1
)

var (
	winDivertDLL = syscall.NewLazyDLL("WinDivert.dll")
	procOpen     = winDivertDLL.NewProc("WinDivertOpen")
	procRecv     = winDivertDLL.NewProc("WinDivertRecv")
	procSend     = winDivertDLL.NewProc("WinDivertSend")
	procShutdown = winDivertDLL.NewProc("WinDivertShutdown")
	procClose    = winDivertDLL.NewProc("WinDivertClose")
)

// Address — WINDIVERT_ADDRESS из windivert.h (80 байт).
//
// Flags — битовое поле: Layer:8 | Event:8 | Sniffed | Outbound | Loopback |
// Impostor | IPv6 | IPChecksum | TCPChecksum | UDPChecksum | Reserved1:8.
type Address struct {
	Timestamp int64
	Flags     uint32
	Reserved  uint32
	Data      [64]byte
}

// Outbound сообщает, что пакет уходит в сеть.
func (a Address) Outbound() bool { return a.Flags&(1<<17) != 0 }

// IPv6 сообщает, что пакет IPv6.
func (a Address) IPv6() bool { return a.Flags&(1<<20) != 0 }

// Impostor сообщает, что пакет выпущен самой WinDivert.
func (a Address) Impostor() bool { return a.Flags&(1<<19) != 0 }

// Capture — реализация ports.PacketIO поверх WinDivert.
type Capture struct {
	handle uintptr

	frames chan model.Frame
	done   chan struct{}
	once   sync.Once

	mu  sync.Mutex
	err error
}

// Open открывает перехват с заданным фильтром (пустой — DefaultFilter).
func Open(filter string) (*Capture, error) {
	if filter == "" {
		filter = DefaultFilter
	}

	if err := winDivertDLL.Load(); err != nil {
		return nil, fmt.Errorf("windivert: не удалось загрузить WinDivert.dll (положите её и WinDivert64.sys рядом с программой): %w", err)
	}

	filterPointer, err := syscall.BytePtrFromString(filter)
	if err != nil {
		return nil, fmt.Errorf("windivert: некорректный фильтр: %w", err)
	}

	handle, _, callErr := procOpen.Call(
		uintptr(unsafe.Pointer(filterPointer)),
		layerNetwork,
		priorityNone,
		0,
	)
	if handle == 0 || handle == ^uintptr(0) {
		return nil, fmt.Errorf("windivert: WinDivertOpen: %v (нужен запуск от администратора и установленный драйвер)", callErr)
	}

	capture := &Capture{
		handle: handle,
		frames: make(chan model.Frame, 256),
		done:   make(chan struct{}),
	}
	go capture.readLoop()

	return capture, nil
}

// Recv возвращает следующий кадр или завершается по отмене контекста.
func (c *Capture) Recv(ctx context.Context) (model.Frame, error) {
	select {
	case <-ctx.Done():
		return model.Frame{}, ctx.Err()
	case <-c.done:
		c.mu.Lock()
		err := c.err
		c.mu.Unlock()
		if err != nil {
			return model.Frame{}, err
		}
		return model.Frame{}, ports.ErrClosed
	case frame := <-c.frames:
		return frame, nil
	}
}

// Send отправляет кадры в порядке перечисления.
func (c *Capture) Send(ctx context.Context, frames ...model.Frame) error {
	for _, frame := range frames {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.sendOne(frame); err != nil {
			return err
		}
	}
	return nil
}

// Close освобождает драйвер и будит ожидающий Recv.
func (c *Capture) Close() error {
	c.once.Do(func() {
		close(c.done)
		if c.handle != 0 {
			_, _, _ = procShutdown.Call(c.handle, shutdownRecv)
			_, _, _ = procClose.Call(c.handle)
			c.handle = 0
		}
	})
	return nil
}

func (c *Capture) readLoop() {
	buffer := make([]byte, 0xffff+64)
	for {
		frame, err := c.read(buffer)
		if err != nil {
			c.fail(err)
			return
		}
		select {
		case c.frames <- frame:
		case <-c.done:
			return
		}
	}
}

func (c *Capture) read(buffer []byte) (model.Frame, error) {
	var (
		address  Address
		received uint32
	)

	ok, _, callErr := procRecv.Call(
		c.handle,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(uint32(len(buffer))),
		uintptr(unsafe.Pointer(&received)),
		uintptr(unsafe.Pointer(&address)),
	)
	if ok == 0 {
		return model.Frame{}, fmt.Errorf("windivert: WinDivertRecv: %v", callErr)
	}

	data := make([]byte, int(received))
	copy(data, buffer[:received])

	direction := model.DirectionInbound
	if address.Outbound() {
		direction = model.DirectionOutbound
	}

	return model.Frame{
		Data:      data,
		Direction: direction,
		Injected:  address.Impostor(),
		Addr:      address,
		Timestamp: time.Now(),
	}, nil
}

func (c *Capture) sendOne(frame model.Frame) error {
	if len(frame.Data) == 0 {
		return errors.New("windivert: пустой кадр")
	}

	address, ok := frame.Addr.(Address)
	if !ok {
		return errors.New("windivert: у кадра нет адреса перехвата")
	}

	// Инжект обязан уходить в сеть: выставляем бит Outbound на всякий случай,
	// даже если адрес пришёл от пакета, пойманного на входе.
	address.Flags |= 1 << 17

	var sent uint32
	okCall, _, callErr := procSend.Call(
		c.handle,
		uintptr(unsafe.Pointer(&frame.Data[0])),
		uintptr(uint32(len(frame.Data))),
		uintptr(unsafe.Pointer(&sent)),
		uintptr(unsafe.Pointer(&address)),
	)
	if okCall == 0 {
		return fmt.Errorf("windivert: WinDivertSend: %v", callErr)
	}
	return nil
}

func (c *Capture) fail(err error) {
	c.mu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.mu.Unlock()
	if c.handle != 0 {
		_, _, _ = procClose.Call(c.handle)
		c.handle = 0
	}
	close(c.done)
}
