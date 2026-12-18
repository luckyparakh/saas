package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/luckyparakh/pulse/internal/platform/config"
	"github.com/luckyparakh/pulse/internal/platform/logs"
	"github.com/luckyparakh/pulse/internal/platform/postgres"
	"github.com/luckyparakh/pulse/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "identity run: %s", err)
		os.Exit(1)
	}
}
func run() error {
	cfg, err := config.Load("identity", ":8081", os.Getenv)
	if err != nil {
		return err
	}

	logger := logs.New(os.Stdout, cfg.Service, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.Service)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := server.New(logger)
	srv.AddCheck("postgres", db.Ping)
	return srv.Run(ctx, cfg.HTTPAddr, cfg.ShutdownTimeout)
}
