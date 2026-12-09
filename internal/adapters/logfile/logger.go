// Package logfile — файловый логгер с разбиением по дням.
//
// Каждый день пишется в отдельный файл gohomedpi-YYYY-MM-DD.log (JSON Lines),
// рядом, если задан, идёт человекочитаемый вывод в консоль.
package logfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

const (
	dayLayout        = "2006-01-02"
	fileNamePrefix   = "gohomedpi-"
	fileNameSuffix   = ".log"
	consoleTimestamp = "15:04:05"
)

var fileNamePattern = regexp.MustCompile(`^gohomedpi-(\d{4}-\d{2}-\d{2})\.log$`)

// Level — уровень важности записи.
type Level int

const (
	// LevelDebug — подробности для отладки.
	LevelDebug Level = iota
	// LevelInfo — обычные события.
	LevelInfo
	// LevelWarn — подозрительные, но не фатальные события.
	LevelWarn
	// LevelError — ошибки.
	LevelError
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "debug"
	case LevelInfo:
		return "info"
	case LevelWarn:
		return "warn"
	case LevelError:
		return "error"
	default:
		return "unknown"
	}
}

func (l Level) short() string {
	switch l {
	case LevelDebug:
		return "DBG"
	case LevelInfo:
		return "INF"
	case LevelWarn:
		return "WRN"
	case LevelError:
		return "ERR"
	default:
		return "???"
	}
}

// ParseLevel разбирает уровень из конфигурации.
func ParseLevel(value string) (Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return LevelDebug, nil
	case "info", "":
		return LevelInfo, nil
	case "warn", "warning":
		return LevelWarn, nil
	case "error":
		return LevelError, nil
	default:
		return LevelInfo, fmt.Errorf("неизвестный уровень логирования %q", value)
	}
}

// Options — параметры логгера.
type Options struct {
	Dir        string
	Level      Level
	MaxAgeDays int
	Console    io.Writer
	Clock      ports.Clock
}

// Logger пишет записи в файл дня и, если задан, в консоль.
type Logger struct {
	mu         sync.Mutex
	dir        string
	level      Level
	maxAgeDays int
	console    io.Writer
	clock      ports.Clock
	file       *os.File
	day        string
	closed     bool
}

type record struct {
	Time   string         `json:"time"`
	Level  string         `json:"level"`
	Msg    string         `json:"msg"`
	Fields map[string]any `json:"fields,omitempty"`
}

// New создаёт логгер, каталог логов и файл текущего дня.
func New(options Options) (*Logger, error) {
	if strings.TrimSpace(options.Dir) == "" {
		return nil, errors.New("logfile: не задан каталог логов")
	}
	if options.Clock == nil {
		return nil, errors.New("logfile: не задан источник времени")
	}
	if err := os.MkdirAll(options.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("logfile: каталог %s: %w", options.Dir, err)
	}

	logger := &Logger{
		dir:        options.Dir,
		level:      options.Level,
		maxAgeDays: options.MaxAgeDays,
		console:    options.Console,
		clock:      options.Clock,
	}
	if err := logger.cleanup(); err != nil {
		return nil, err
	}
	if err := logger.openDay(logger.clock.Now()); err != nil {
		return nil, err
	}

	return logger, nil
}

// Debug пишет запись уровня debug.
func (l *Logger) Debug(msg string, attrs ...ports.Attr) {
	l.write(LevelDebug, msg, attrs)
}

// Info пишет запись уровня info.
func (l *Logger) Info(msg string, attrs ...ports.Attr) {
	l.write(LevelInfo, msg, attrs)
}

// Warn пишет запись уровня warn.
func (l *Logger) Warn(msg string, attrs ...ports.Attr) {
	l.write(LevelWarn, msg, attrs)
}

// Error пишет запись уровня error.
func (l *Logger) Error(msg string, attrs ...ports.Attr) {
	l.write(LevelError, msg, attrs)
}

// Close закрывает файл дня.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return nil
	}
	l.closed = true
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *Logger) write(level Level, message string, attrs []ports.Attr) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed || level < l.level {
		return
	}

	moment := l.clock.Now()
	if moment.Format(dayLayout) != l.day {
		// Файл недоступен — не теряем запись, продолжаем писать в консоль.
		if err := l.openDay(moment); err != nil {
			l.file = nil
		}
	}

	entry := record{
		Time:  moment.Format(time.RFC3339Nano),
		Level: level.String(),
		Msg:   message,
	}
	if len(attrs) > 0 {
		entry.Fields = make(map[string]any, len(attrs))
		for _, attr := range attrs {
			entry.Fields[attr.Key] = attr.Value
		}
	}

	if l.file != nil {
		if line, err := json.Marshal(entry); err == nil {
			_, _ = l.file.Write(append(line, '\n'))
		}
	}

	if l.console != nil {
		_, _ = fmt.Fprintf(l.console, "%s %s %s%s\n",
			moment.Format(consoleTimestamp), level.short(), message, formatAttrs(attrs))
	}
}

func (l *Logger) openDay(moment time.Time) error {
	day := moment.Format(dayLayout)
	name := filepath.Join(l.dir, fileNamePrefix+day+fileNameSuffix)

	file, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("logfile: открытие %s: %w", name, err)
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	l.file = file
	l.day = day
	return nil
}

func (l *Logger) cleanup() error {
	if l.maxAgeDays <= 0 {
		return nil
	}

	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return fmt.Errorf("logfile: чтение каталога %s: %w", l.dir, err)
	}

	cutoff := l.clock.Now().AddDate(0, 0, -l.maxAgeDays)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matches := fileNamePattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			continue
		}
		day, err := time.Parse(dayLayout, matches[1])
		if err != nil {
			continue
		}
		if day.Before(cutoff) {
			_ = os.Remove(filepath.Join(l.dir, entry.Name()))
		}
	}

	return nil
}

func formatAttrs(attrs []ports.Attr) string {
	if len(attrs) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, attr := range attrs {
		builder.WriteByte(' ')
		builder.WriteString(attr.Key)
		builder.WriteByte('=')
		if text, ok := attr.Value.(string); ok && strings.ContainsAny(text, " \t") {
			fmt.Fprintf(&builder, "%q", text)
		} else {
			fmt.Fprintf(&builder, "%v", attr.Value)
		}
	}
	return builder.String()
}
