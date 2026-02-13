package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/kvisidisi/api-monitor_tg-bot/internal/alert"
	"github.com/kvisidisi/api-monitor_tg-bot/internal/bot"
	"github.com/kvisidisi/api-monitor_tg-bot/internal/config"
	"github.com/kvisidisi/api-monitor_tg-bot/internal/monitor"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	botClient := bot.NewAPIClient(cfg.BotToken, logger)
	burst := alert.NewService(botClient, cfg.SecondAccountUserID, cfg.SignalPrefix, cfg.BurstInterval, cfg.BurstMaxMessages, logger)
	control := bot.NewControl(botClient, cfg.SecondAccountUserID, burst, logger)
	mon := monitor.NewService(cfg, func(eventCtx context.Context, event monitor.Event) error {
		burst.StartOrReplace(ctx, alert.Event{
			SourceTitle: event.SourceTitle,
			MessageID:   event.MessageID,
			Preview:     event.Preview,
			PostLink:    event.PostLink,
			XLinks:      event.XLinks,
		})
		return nil
	}, logger)

	errCh := make(chan error, 2)
	go func() { errCh <- mon.Run(ctx) }()
	go func() { errCh <- control.Run(ctx) }()

	select {
	case <-ctx.Done():
		return nil
	case runErr := <-errCh:
		stop()
		if errors.Is(runErr, context.Canceled) {
			return nil
		}
		return runErr
	}
}

func newLogger(level string) *slog.Logger {
	var slogLevel slog.Level
	switch level {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slogLevel})
	return slog.New(handler)
}
