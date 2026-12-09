package cmd

import "github.com/spf13/cobra"

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Запустить утилиту и открыть доступ к YouTube",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// TODO: запустить перехват трафика и применить выбранную стратегию.
		return nil
	},
}

func init() {
	rootCmd.AddCommand(startCmd)
}
