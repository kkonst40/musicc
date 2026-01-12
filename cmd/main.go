package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/kkonst40/musicc/internal/api"
	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/service"
	"github.com/kkonst40/musicc/internal/utils"
)

func main() {
	cfg, err := config.New()
	if err != nil {
		log.Fatalf("Config loading error: %v", err.Error())
	}

	slog.SetDefault(setupLogger(cfg.Env))

	currDir, err := utils.GetCurrentDir()
	if err != nil {
		log.Fatalf("Getting current directory error: %v", err.Error())
	}

	downloadService, err := service.New(cfg, currDir)
	if err != nil {
		log.Fatalf("Download service init error: %v", err.Error())
	}
	bot, err := api.New(downloadService, cfg, currDir)
	if err != nil {
		log.Fatalf("Bot init error: %v", err.Error())
	}

	bot.Run()
}

func setupLogger(env string) *slog.Logger {
	lvl := slog.LevelDebug
	if env == "prod" {
		lvl = slog.LevelInfo
	}

	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
