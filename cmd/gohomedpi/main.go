package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	os.Exit(cli.Execute(ctx, os.Stdout, os.Stderr))
}
