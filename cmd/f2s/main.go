package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/heinhtetzaw346/f2s-cli/internal/app"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(app.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, version))
}
