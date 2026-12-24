package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"lucia/internal/agent"
	"lucia/internal/ai"
	"lucia/internal/bot"
	"lucia/internal/config"
	"lucia/internal/downloader"
	"lucia/internal/group"
	"lucia/internal/reminder"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if err := run(logger); err != nil {
		logger.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("create data directory %q: %w", cfg.DataDir, err)
	}

	provider, err := ai.NewProvider(cfg.AI)
	if err != nil {
		return fmt.Errorf("initialize AI provider: %w", err)
	}

	reminderDBPath := filepath.Join(cfg.DataDir, "reminders.db")
	reminderStore, err := reminder.NewStore(reminderDBPath)
	if err != nil {
		return fmt.Errorf("initialize reminder store: %w", err)
	}
	defer reminderStore.Close()

	groupDBPath := filepath.Join(cfg.DataDir, "group.db")
	groupStore, err := group.NewStore(groupDBPath)
	if err != nil {
		return fmt.Errorf("initialize group store: %w", err)
	}
	defer groupStore.Close()

	dl := downloader.New(cfg.Downloader)
	ag := agent.New(provider, reminderStore, groupStore, cfg.BotName, cfg.Timezone, cfg.TimezoneName)
	router := bot.NewRouter(cfg, dl, ag, reminderStore, groupStore, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	waClient, err := bot.NewClient(ctx, cfg, router, logger)
	if err != nil {
		return fmt.Errorf("initialize whatsapp client: %w", err)
	}

	if err := waClient.Connect(ctx); err != nil {
		return fmt.Errorf("connect to whatsapp: %w", err)
	}
	defer waClient.Disconnect()

	scheduler := reminder.NewScheduler(reminderStore, groupStore, waClient, cfg.Scheduler, cfg.Timezone, logger)
	go scheduler.Run(ctx)

	logger.Info("lucia bot is running",
		"bot_name", cfg.BotName,
		"ai_provider", provider.Name(),
		"model", cfg.AI.Model,
		"timezone", cfg.TimezoneName,
		"allow_all_groups", cfg.AllowAllGroups,
	)

	<-ctx.Done()
	logger.Info("shutting down gracefully")
	return nil
}
