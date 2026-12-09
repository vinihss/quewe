package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/app"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/config"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/logging"
)

func runServer(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New("quewe", cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer application.Close()

	return application.Run(ctx)
}
