package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

// rootCmd — корневая команда gohomedpi. Без подкоманды показывает справку.
var rootCmd = &cobra.Command{
	Use:   "gohomedpi",
	Short: "Утилита для обхода DPI",
	Long: `GoHomeDPI — исследовательская утилита для обхода DPI.

Основной приём — фрагментация пакетов и смежные стратегии десинхронизации
соединения. На текущий момент целевая платформа — Windows.`,
	SilenceUsage:  true,
	SilenceErrors: false,
}

// Execute запускает CLI и завершает процесс с ненулевым кодом при ошибке.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
