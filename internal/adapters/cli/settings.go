package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
)

func (r *runner) settingsCommand() *cobra.Command {
	command := &cobra.Command{
		Use:     "settings",
		Aliases: []string{"setting"},
		Short:   "Настроить приложение",
		Args:    cobra.NoArgs,
	}

	show := &cobra.Command{
		Use:   "show",
		Short: "Показать действующую конфигурацию",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.openSettings(cmd.Context())
			if err != nil {
				return err
			}
			return writeJSON(r.stdout, env.cfg)
		},
	}

	path := &cobra.Command{
		Use:   "path",
		Short: "Показать пути к конфигурации и логам",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.openSettings(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Fprintf(r.stdout, "конфигурация: %s\n", env.repo.Path())
			fmt.Fprintf(r.stdout, "логи:         %s\n", r.resolveLogDir(env.cfg, env.repo.Path()))
			return nil
		},
	}

	validateCommand := &cobra.Command{
		Use:   "validate",
		Short: "Проверить конфигурацию",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := r.openSettings(cmd.Context())
			if err != nil {
				return err
			}
			if err := validate.Config(env.cfg); err != nil {
				return fmt.Errorf("%s: %w", env.repo.Path(), err)
			}
			fmt.Fprintf(r.stdout, "конфигурация корректна: %s\n", env.repo.Path())
			return nil
		},
	}

	command.AddCommand(show, path, validateCommand)
	return command
}
