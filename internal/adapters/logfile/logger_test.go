package logfile_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/logfile"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func dayFile(dir string, day time.Time) string {
	return filepath.Join(dir, "gohomedpi-"+day.Format("2006-01-02")+".log")
}

func TestWritesDailyFiles(t *testing.T) {
	directory := t.TempDir()
	clock := &fakeClock{now: time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC)}
	var console bytes.Buffer

	logger, err := logfile.New(logfile.Options{
		Dir:     directory,
		Level:   logfile.LevelDebug,
		Console: &console,
		Clock:   clock,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = logger.Close() }()

	logger.Info("первый день", ports.Attr{Key: "host", Value: "youtube.com"})

	firstFile := dayFile(directory, clock.now)
	data, err := os.ReadFile(firstFile)
	if err != nil {
		t.Fatalf("чтение %s: %v", firstFile, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("ожидали 1 строку, получили %d: %q", len(lines), data)
	}

	var entry struct {
		Time   string         `json:"time"`
		Level  string         `json:"level"`
		Msg    string         `json:"msg"`
		Fields map[string]any `json:"fields"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("разбор JSONL: %v", err)
	}
	if entry.Msg != "первый день" {
		t.Fatalf("Msg = %q", entry.Msg)
	}
	if entry.Level != "info" {
		t.Fatalf("Level = %q", entry.Level)
	}
	if entry.Fields["host"] != "youtube.com" {
		t.Fatalf("поле host = %v", entry.Fields["host"])
	}
	if !strings.Contains(console.String(), "INF первый день") {
		t.Fatalf("консольный вывод: %q", console.String())
	}

	// Смена суток должна создать новый файл, старый — не тронуть.
	clock.now = time.Date(2026, 12, 10, 0, 0, 5, 0, time.UTC)
	logger.Info("второй день")

	secondFile := dayFile(directory, clock.now)
	if _, err := os.Stat(secondFile); err != nil {
		t.Fatalf("файл второго дня не создан: %v", err)
	}
	if _, err := os.Stat(firstFile); err != nil {
		t.Fatalf("файл первого дня исчез: %v", err)
	}
}

func TestLevelFilter(t *testing.T) {
	directory := t.TempDir()
	clock := &fakeClock{now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}

	logger, err := logfile.New(logfile.Options{
		Dir:   directory,
		Level: logfile.LevelInfo,
		Clock: clock,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = logger.Close() }()

	logger.Debug("отладка не должна попасть в файл")
	logger.Info("событие")

	data, err := os.ReadFile(dayFile(directory, clock.now))
	if err != nil {
		t.Fatalf("чтение: %v", err)
	}
	if strings.Contains(string(data), "отладка") {
		t.Fatalf("debug-запись попала в файл: %q", data)
	}
	if !strings.Contains(string(data), "событие") {
		t.Fatalf("info-запись потерялась: %q", data)
	}
}

func TestCleanupRemovesOldFiles(t *testing.T) {
	directory := t.TempDir()
	oldFile := filepath.Join(directory, "gohomedpi-2020-01-01.log")
	if err := os.WriteFile(oldFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	freshFile := filepath.Join(directory, "gohomedpi-2026-12-08.log")
	if err := os.WriteFile(freshFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	clock := &fakeClock{now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	logger, err := logfile.New(logfile.Options{
		Dir:        directory,
		Level:      logfile.LevelInfo,
		MaxAgeDays: 30,
		Clock:      clock,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = logger.Close() }()

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("старый файл не удалён: %v", err)
	}
	if _, err := os.Stat(freshFile); err != nil {
		t.Fatalf("свежий файл удалён зря: %v", err)
	}
}

func TestParseLevel(t *testing.T) {
	cases := map[string]logfile.Level{
		"debug":   logfile.LevelDebug,
		"info":    logfile.LevelInfo,
		"warning": logfile.LevelWarn,
		"error":   logfile.LevelError,
	}
	for value, want := range cases {
		got, err := logfile.ParseLevel(value)
		if err != nil {
			t.Fatalf("ParseLevel(%q): %v", value, err)
		}
		if got != want {
			t.Fatalf("ParseLevel(%q) = %v, ожидали %v", value, got, want)
		}
	}
	if _, err := logfile.ParseLevel("trace"); err == nil {
		t.Fatal("ожидали ошибку на неизвестный уровень")
	}
}
