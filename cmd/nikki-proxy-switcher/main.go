package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nikki-proxy-switcher/internal/cli"
)

var version = "v1.0.1"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.New(version).ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "nikki-proxy-switcher:", err)
		os.Exit(1)
	}
}
