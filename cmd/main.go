package main

import (
	"log/slog"
	"os"

	"musicc/internal/api/tgbot"
	"musicc/internal/config"
	"musicc/internal/services/download"
)

const (
	envDev  = "dev"
	envProd = "prod"
)

func main() {
	logger := setupLogger(envDev)
	config := config.New(logger)
	err := makeDir(config.TempStoragePath)
	if err != nil {
		logger.Error(err.Error())
		panic(err)
	}
	ds := download.New(logger, config)

	mb := tgbot.New(ds, logger, config)
	mb.Run()
}

func setupLogger(env string) *slog.Logger {
	var log *slog.Logger

	switch env {
	case envDev:
		log = slog.New(
			slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}),
		)
	case envProd:
		log = slog.New(
			slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
		)
	}

	return log
}

func makeDir(dir string) error {
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		return err
	}
	return nil
}
