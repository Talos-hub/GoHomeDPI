package cli

import (
	"github.com/spf13/cobra"

	"github.com/Talos-hub/GoHomeDPI/internal/app"
)

func (r *runner) startCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Запустить утилиту и открыть доступ к YouTube",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.open(cmd.Context())
			if err != nil {
				return err
			}
			defer env.Close()

			starter := &app.Start{Config: env.repo, Log: env.log}
			return starter.Run(cmd.Context())
		},
	}
}
