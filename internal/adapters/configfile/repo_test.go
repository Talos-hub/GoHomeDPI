package configfile_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/configfile"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

func newRepo(t *testing.T) *configfile.Repo {
	t.Helper()
	repo, err := configfile.New(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("configfile.New: %v", err)
	}
	return repo
}

func TestLoadCreatesDefaultConfig(t *testing.T) {
	repo := newRepo(t)
	if repo.Exists() {
		t.Fatal("файл не должен существовать до первой загрузки")
	}

	cfg, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Version != model.CurrentConfigVersion {
		t.Fatalf("Version = %d", cfg.Version)
	}
	if !repo.Exists() {
		t.Fatal("Load должен создать файл по умолчанию")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	repo := newRepo(t)

	cfg := model.DefaultConfig()
	cfg.Defaults.TTL = 13
	cfg.Profiles[0].Strategy.SplitPos = []int{3, 7}

	if err := repo.Save(context.Background(), cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Defaults.TTL != 13 {
		t.Fatalf("TTL = %d, ожидали 13", loaded.Defaults.TTL)
	}
	if len(loaded.Profiles) != 1 || len(loaded.Profiles[0].Strategy.SplitPos) != 2 {
		t.Fatalf("профили не пережили сохранение: %+v", loaded.Profiles)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"version": 1, "surprise": true}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	repo, err := configfile.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := repo.Load(context.Background()); err == nil {
		t.Fatal("ожидали ошибку на неизвестное поле")
	} else if !strings.Contains(err.Error(), "surprise") {
		t.Fatalf("ошибка не упоминает неизвестное поле: %v", err)
	}
}

func TestTrailingDataRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"version": 1} {"version": 2}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	repo, err := configfile.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := repo.Load(context.Background()); err == nil {
		t.Fatal("ожидали ошибку на лишние данные после JSON")
	}
}
