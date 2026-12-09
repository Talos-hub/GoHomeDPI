// Package configfile хранит конфигурацию в JSON рядом с бинарником
// (по умолчанию в %ProgramData%\GoHomeDPI\config.json).
package configfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

// FileName — имя файла конфигурации.
const FileName = "config.json"

// Repo — JSON-хранилище конфигурации.
type Repo struct {
	path string
}

// New создаёт хранилище. Пустой path означает путь по умолчанию.
func New(path string) (*Repo, error) {
	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = defaultPath
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("путь к конфигурации: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return nil, fmt.Errorf("каталог конфигурации: %w", err)
	}

	return &Repo{path: absolute}, nil
}

// DefaultPath выбирает доступный каталог: сначала ProgramData, затем
// LOCALAPPDATA, затем текущий каталог.
func DefaultPath() (string, error) {
	for _, base := range []string{os.Getenv("ProgramData"), os.Getenv("LOCALAPPDATA")} {
		if base == "" {
			continue
		}
		directory := filepath.Join(base, "GoHomeDPI")
		if err := os.MkdirAll(directory, 0o755); err != nil {
			continue
		}
		if writable(directory) {
			return filepath.Join(directory, FileName), nil
		}
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", errors.New("не удалось определить каталог конфигурации: ProgramData и LOCALAPPDATA недоступны")
	}
	return filepath.Join(workingDirectory, FileName), nil
}

func writable(directory string) bool {
	file, err := os.CreateTemp(directory, ".write-test-*")
	if err != nil {
		return false
	}
	name := file.Name()
	_ = file.Close()
	_ = os.Remove(name)
	return true
}

// Path возвращает абсолютный путь к файлу конфигурации.
func (r *Repo) Path() string {
	return r.path
}

// Exists сообщает, существует ли уже файл конфигурации.
func (r *Repo) Exists() bool {
	_, err := os.Stat(r.path)
	return err == nil
}

// Load читает конфигурацию. Если файла нет — создаёт его со значениями
// по умолчанию, чтобы первый запуск не требовал ручной подготовки.
func (r *Repo) Load(_ context.Context) (model.Config, error) {
	data, err := os.ReadFile(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		cfg := model.DefaultConfig()
		if saveErr := r.Save(context.Background(), cfg); saveErr != nil {
			return model.Config{}, saveErr
		}
		return cfg, nil
	}
	if err != nil {
		return model.Config{}, fmt.Errorf("чтение %s: %w", r.path, err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var cfg model.Config
	if err := decoder.Decode(&cfg); err != nil {
		return model.Config{}, fmt.Errorf("%s: %w", r.path, err)
	}
	var tail json.RawMessage
	if err := decoder.Decode(&tail); !errors.Is(err, io.EOF) {
		return model.Config{}, fmt.Errorf("%s: лишние данные после JSON", r.path)
	}

	return cfg, nil
}

// Save записывает конфигурацию атомарно: временный файл, затем замена.
func (r *Repo) Save(_ context.Context, cfg model.Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("сериализация конфигурации: %w", err)
	}
	data = append(data, '\n')

	directory := filepath.Dir(r.path)
	temp, err := os.CreateTemp(directory, ".config-*.json")
	if err != nil {
		return fmt.Errorf("временный файл конфигурации: %w", err)
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("запись конфигурации: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("сброс конфигурации на диск: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("закрытие временного файла: %w", err)
	}
	if err := os.Rename(tempName, r.path); err != nil {
		return fmt.Errorf("замена %s: %w", r.path, err)
	}

	return nil
}
