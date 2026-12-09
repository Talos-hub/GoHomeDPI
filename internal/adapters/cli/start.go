package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/windivert"
	"github.com/Talos-hub/GoHomeDPI/internal/app"
	"github.com/Talos-hub/GoHomeDPI/internal/core/autottl"
)

func (r *runner) startCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Запустить утилиту и открыть доступ к YouTube",
		Long: `Перехватывает исходящие TCP-сегменты на порт 443, разрезает TLS ClientHello
на несколько сегментов и отправляет фейковый пакет с чужим SNI и малым TTL,
чтобы DPI не смог разобрать имя хоста.

Требования: запуск от имени администратора, файлы WinDivert.dll и
WinDivert64.sys рядом с программой. Прервать — Ctrl+C.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.open(cmd.Context())
			if err != nil {
				return err
			}
			defer env.Close()

			capture, err := windivert.Open(windivert.DefaultFilter)
			if err != nil {
				return err
			}
			defer func() { _ = capture.Close() }()

			runner := &app.Run{
				Config: env.repo,
				IO:     capture,
				Log:    env.log,
				TTL:    autottl.New(5 * time.Minute),
			}
			return runner.Run(cmd.Context())
		},
	}
}
