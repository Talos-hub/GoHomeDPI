package cmd

import "github.com/spf13/cobra"

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Проверить доступность YouTube и скорость ответа",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// TODO: сделать запрос к YouTube и замерить время ответа,
		// затем вывести результат проверки.
		return nil
	},
}

func init() {
	rootCmd.AddCommand(checkCmd)
}
