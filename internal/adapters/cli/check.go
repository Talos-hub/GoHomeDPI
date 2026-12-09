package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/network"
	"github.com/Talos-hub/GoHomeDPI/internal/app"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

// defaultCheckTarget — адрес, который проверяется по умолчанию.
const defaultCheckTarget = "https://www.youtube.com/"

func (r *runner) checkCommand() *cobra.Command {
	var (
		asJSON bool
		target string
	)

	command := &cobra.Command{
		Use:   "check",
		Short: "Проверить доступность YouTube",
		Long: `Выполняет DNS-запрос, TCP-соединение, полный TLS-handshake с проверкой
сертификата и HTTP-запрос.

Быстрый ответ сам по себе успехом не считается: DPI умеет мгновенно присылать
поддельный RST. Код выхода 0 — доступность подтверждена, 1 — заблокировано.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.open(cmd.Context())
			if err != nil {
				return err
			}
			defer env.Close()

			checker := &app.Check{
				Prober: network.New(8 * time.Second),
				Log:    env.log,
			}

			results, err := checker.Run(cmd.Context(), []model.CheckTarget{{URL: target}})
			if err != nil {
				return err
			}

			if asJSON {
				if err := writeJSON(r.stdout, results); err != nil {
					return err
				}
			} else if err := writeCheckTable(r.stdout, results); err != nil {
				return err
			}

			for _, result := range results {
				if !result.OK {
					return errCheckFailed
				}
			}
			return nil
		},
	}

	command.Flags().BoolVar(&asJSON, "json", false, "вывести результат в JSON")
	command.Flags().StringVar(&target, "target", defaultCheckTarget, "адрес для проверки")
	return command
}
