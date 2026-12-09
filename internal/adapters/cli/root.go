package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/clock"
	"github.com/Talos-hub/GoHomeDPI/internal/adapters/configfile"
	"github.com/Talos-hub/GoHomeDPI/internal/adapters/logfile"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

// errCheckFailed означает, что проверка выполнена, но доступности нет.
var errCheckFailed = errors.New("проверка не пройдена")

// Execute собирает CLI, выполняет команду и возвращает код выхода.
//
// Коды: 0 — успех, 1 — ошибка или заблокировано, 2 — возможность не реализована.
func Execute(ctx context.Context, stdout, stderr io.Writer) int {
	runner := &runner{stdout: stdout, stderr: stderr}
	root := runner.rootCommand()

	if err := root.ExecuteContext(ctx); err != nil {
		switch {
		case errors.Is(err, errCheckFailed):
			return 1
		case errors.Is(err, ports.ErrUnsupported):
			fmt.Fprintln(stderr, err)
			return 2
		default:
			fmt.Fprintln(stderr, "ошибка:", err)
			return 1
		}
	}
	return 0
}

type runner struct {
	stdout io.Writer
	stderr io.Writer

	configPath string
	logDir     string
	verbose    bool
}

func (r *runner) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "gohomedpi",
		Short: "Утилита для обхода DPI",
		Long: `GoHomeDPI — исследовательская утилита для обхода DPI.

Основной приём — разрыв TLS ClientHello на несколько сегментов, чтобы DPI не
смог разобрать SNI, плюс смежные стратегии десинхронизации. Для UDP/443
используется гибрид: сначала фрагментация QUIC Initial, при неудаче — блокировка.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetOut(r.stdout)
	root.SetErr(r.stderr)

	flags := root.PersistentFlags()
	flags.StringVar(&r.configPath, "config", "", "путь к config.json (по умолчанию в %ProgramData%\\GoHomeDPI)")
	flags.StringVar(&r.logDir, "log-dir", "", "каталог логов (по умолчанию рядом с конфигом, подкаталог log)")
	flags.BoolVar(&r.verbose, "verbose", false, "подробный вывод (уровень debug)")

	root.AddCommand(r.checkCommand(), r.startCommand(), r.settingsCommand())
	return root
}

// environment — общие зависимости одной команды.
type environment struct {
	repo   *configfile.Repo
	cfg    model.Config
	log    ports.Logger
	closer func() error
}

func (e *environment) Close() {
	if e.closer != nil {
		_ = e.closer()
	}
}

// open загружает конфигурацию и создаёт файловый логгер.
func (r *runner) open(ctx context.Context) (*environment, error) {
	repo, err := configfile.New(r.configPath)
	if err != nil {
		return nil, err
	}

	cfg, err := repo.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("загрузка конфигурации: %w", err)
	}
	if err := validate.Config(cfg); err != nil {
		return nil, fmt.Errorf("конфигурация %s: %w", repo.Path(), err)
	}

	level, err := logfile.ParseLevel(cfg.Log.Level)
	if err != nil {
		return nil, err
	}
	if r.verbose {
		level = logfile.LevelDebug
	}

	logger, err := logfile.New(logfile.Options{
		Dir:        r.resolveLogDir(cfg, repo.Path()),
		Level:      level,
		MaxAgeDays: cfg.Log.MaxAgeDays,
		Console:    r.stderr,
		Clock:      clock.System{},
	})
	if err != nil {
		return nil, err
	}

	return &environment{
		repo:   repo,
		cfg:    cfg,
		log:    logger,
		closer: logger.Close,
	}, nil
}

// openSettings открывает конфигурацию без файлового логгера: команды настроек
// не должны требовать права записи в каталог логов.
func (r *runner) openSettings(ctx context.Context) (*environment, error) {
	repo, err := configfile.New(r.configPath)
	if err != nil {
		return nil, err
	}

	cfg, err := repo.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("загрузка конфигурации: %w", err)
	}

	return &environment{repo: repo, cfg: cfg, log: nopLogger{}}, nil
}

func (r *runner) resolveLogDir(cfg model.Config, configPath string) string {
	if r.logDir != "" {
		return r.logDir
	}
	if cfg.Log.Dir != "" {
		return cfg.Log.Dir
	}
	return filepath.Join(filepath.Dir(configPath), "log")
}

// nopLogger заглушает логи там, где файловый логгер не нужен.
type nopLogger struct{}

func (nopLogger) Debug(string, ...ports.Attr) {}
func (nopLogger) Info(string, ...ports.Attr)  {}
func (nopLogger) Warn(string, ...ports.Attr)  {}
func (nopLogger) Error(string, ...ports.Attr) {}
