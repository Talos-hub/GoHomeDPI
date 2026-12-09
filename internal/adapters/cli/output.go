package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func writeCheckTable(w io.Writer, results []model.CheckResult) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ЦЕЛЬ\tСТАТУС\tTCP,мс\tTLS,мс\tTTFB,мс\tHTTP")

	for _, result := range results {
		status := "заблокировано"
		if result.OK {
			status = "работает"
		}
		code := "-"
		if result.StatusCode != 0 {
			code = strconv.Itoa(result.StatusCode)
		}
		fmt.Fprintf(table, "%s\t%s\t%d\t%d\t%d\t%s\n",
			result.Target, status, result.ConnectMS, result.TLSMS, result.TTFBMS, code)
	}

	if err := table.Flush(); err != nil {
		return err
	}

	for _, result := range results {
		if !result.OK && result.Err != "" {
			fmt.Fprintf(w, "причина: %s\n", result.Err)
		}
	}
	return nil
}
