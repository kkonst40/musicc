package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kkonst40/musicc/internal/api"
	"github.com/kkonst40/musicc/internal/cache"
	memcache "github.com/kkonst40/musicc/internal/cache/memory"
	rediscache "github.com/kkonst40/musicc/internal/cache/redis"
	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/service"
	"github.com/redis/go-redis/v9"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Application error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.New()
	if err != nil {
		return fmt.Errorf("config loading error: %w", err)
	}

	slog.SetDefault(setupLogger(cfg.Env))

	baseDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory error: %w", err)
	}

	downloadService, err := service.New(cfg, baseDir)
	if err != nil {
		return fmt.Errorf("download service init error: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	downloadService.StartCleaner(ctx, 30*time.Minute, time.Hour)

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Address,
		Password: cfg.Redis.Password,
	})
	defer redisClient.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	pingErr := redisClient.Ping(pingCtx).Err()
	cancelPing()
	if pingErr != nil {
		slog.Warn("Redis is unavailable, L2 cache disabled", "error", pingErr)
	}

	l1Cache := memcache.New(cfg.MemoryTTL())
	defer l1Cache.Close()
	l2Cache := rediscache.New(redisClient, cfg.RedisTTL())
	infoCache := cache.NewTwoLevelCache(l1Cache, l2Cache)

	bot, err := api.New(downloadService, infoCache, cfg, baseDir)
	if err != nil {
		return fmt.Errorf("bot init error: %w", err)
	}

	bot.Run(ctx)
	slog.Info("Bot stopped")

	return nil
}

func setupLogger(env string) *slog.Logger {
	lvl := slog.LevelDebug
	if env == "prod" {
		lvl = slog.LevelInfo
	}

	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
