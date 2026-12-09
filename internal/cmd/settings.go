package cmd

import "github.com/spf13/cobra"

var settingsCmd = &cobra.Command{
	Use:     "settings",
	Aliases: []string{"setting"},
	Short:   "Настроить приложение",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// TODO: показать и изменить настройки приложения.
		return nil
	},
}

func init() {
	rootCmd.AddCommand(settingsCmd)
}
