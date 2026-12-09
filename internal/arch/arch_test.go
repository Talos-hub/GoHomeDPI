// Package arch содержит тест, который не даёт слоям гексагональной
// архитектуры слипнуться: ядро не должно знать про адаптеры, ОС и сеть.
package arch

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/Talos-hub/GoHomeDPI/"

// forbiddenStd — пакеты стандартной библиотеки, которых в ядре быть не должно.
var forbiddenStd = map[string]string{
	"os":       "работа с файлами и процессами — удел адаптеров",
	"net":      "сетевые операции — удел адаптеров",
	"net/http": "HTTP-клиент — удел адаптеров",
	"net/url":  "разбор URL — удел адаптеров",
	"os/exec":  "запуск процессов — удел адаптеров",
	"syscall":  "системные вызовы — удел адаптеров",
	"unsafe":   "небезопасные операции в ядре не нужны",
}

func TestCoreDependsOnlyOnPortsAndStandardLibrary(t *testing.T) {
	root := moduleRoot(t)
	coreDirectory := filepath.Join(root, "internal", "core")

	walkErr := filepath.WalkDir(coreDirectory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			relative = path
		}

		for _, imported := range file.Imports {
			importPath, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				t.Fatalf("%s: некорректный import %q", relative, imported.Path.Value)
			}

			if strings.HasPrefix(importPath, modulePath) {
				rest := strings.TrimPrefix(importPath, modulePath)
				if !strings.HasPrefix(rest, "internal/core/") && rest != "internal/ports" {
					t.Errorf("%s импортирует %s: ядру разрешены только стандартная библиотека и internal/ports", relative, importPath)
				}
				continue
			}

			if reason, banned := forbiddenStd[importPath]; banned {
				t.Errorf("%s импортирует %s (%s)", relative, importPath, reason)
			}

			first := importPath
			if index := strings.IndexByte(first, '/'); index >= 0 {
				first = first[:index]
			}
			if strings.Contains(first, ".") {
				t.Errorf("%s импортирует сторонний пакет %s: ядро должно оставаться чистым", relative, importPath)
			}
		}

		return nil
	})
	if walkErr != nil {
		t.Fatalf("обход %s: %v", coreDirectory, walkErr)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()

	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("не удалось найти go.mod")
		}
		directory = parent
	}
}
