package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kkonst40/musicc/internal/utils"
)

type Config struct {
	Env                    string      `json:"env"`
	TempStoragePath        string      `json:"tempStoragePath"`
	BotToken               string      `json:"-"`
	AllowedUserIDs         []int64     `json:"allowedUserIDs"`
	MaxConcurrentDownloads int         `json:"maxConcurrentDownloads"`
	DownloadTimeoutSeconds int         `json:"downloadTimeoutSeconds"`
	Cache                  CacheConfig `json:"cache"`
	Redis                  RedisConfig `json:"redis"`
}

type CacheConfig struct {
	MemoryTTLSeconds int `json:"memoryTTLSeconds"`
	RedisTTLSeconds  int `json:"redisTTLSeconds"`
}

type RedisConfig struct {
	Address string `json:"address"`
	// Password is read only from the REDIS_PASSWORD environment variable (.env).
	Password string `json:"-"`
}

func (c *Config) MemoryTTL() time.Duration {
	return time.Duration(c.Cache.MemoryTTLSeconds) * time.Second
}

func (c *Config) RedisTTL() time.Duration {
	return time.Duration(c.Cache.RedisTTLSeconds) * time.Second
}

func (c *Config) DownloadTimeout() time.Duration {
	return time.Duration(c.DownloadTimeoutSeconds) * time.Second
}

func New() (*Config, error) {
	loadDotEnv()

	cfg := Config{}

	path, explicit, err := findConfigPath()
	if err != nil {
		return nil, err
	}

	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		if err := json.NewDecoder(file).Decode(&cfg); err != nil {
			return nil, fmt.Errorf("failed to parse %s: %w", path, err)
		}
	} else if explicit {
		return nil, fmt.Errorf("config file %q not found", os.Getenv("CONFIG_PATH"))
	}

	applyDefaults(&cfg)

	if err := applyEnv(&cfg); err != nil {
		return nil, err
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// loadDotEnv loads KEY=VALUE pairs from .env (cwd first, then executable dir).
// Variables already set in the process environment take precedence.
func loadDotEnv() {
	candidates := make([]string, 0, 2)
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, ".env"))
	}
	if exeDir, err := utils.GetCurrentDir(); err == nil {
		exeCandidate := filepath.Join(exeDir, ".env")
		if len(candidates) == 0 || candidates[0] != exeCandidate {
			candidates = append(candidates, exeCandidate)
		}
	}

	var data []byte
	for _, candidate := range candidates {
		d, err := os.ReadFile(candidate)
		if err == nil {
			data = d
			break
		}
	}
	if data == nil {
		return
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

func findConfigPath() (path string, explicit bool, err error) {
	if envPath := strings.TrimSpace(os.Getenv("CONFIG_PATH")); envPath != "" {
		if _, err := os.Stat(envPath); err != nil {
			if os.IsNotExist(err) {
				return "", true, nil
			}
			return "", true, err
		}
		return envPath, true, nil
	}

	candidates := make([]string, 0, 2)

	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "config.json"))
	}
	if exeDir, err := utils.GetCurrentDir(); err == nil {
		exeCandidate := filepath.Join(exeDir, "config.json")
		if len(candidates) == 0 || candidates[0] != exeCandidate {
			candidates = append(candidates, exeCandidate)
		}
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, false, nil
		}
	}

	return "", false, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Env == "" {
		cfg.Env = "dev"
	}
	if cfg.TempStoragePath == "" {
		cfg.TempStoragePath = "tempstorage"
	}
	if cfg.MaxConcurrentDownloads <= 0 {
		cfg.MaxConcurrentDownloads = 3
	}
	if cfg.DownloadTimeoutSeconds <= 0 {
		cfg.DownloadTimeoutSeconds = 300
	}
	if cfg.Cache.MemoryTTLSeconds <= 0 {
		cfg.Cache.MemoryTTLSeconds = 120
	}
	if cfg.Cache.RedisTTLSeconds <= 0 {
		cfg.Cache.RedisTTLSeconds = 24 * 60 * 60
	}
	if cfg.Redis.Address == "" {
		cfg.Redis.Address = "localhost:6379"
	}
}

func applyEnv(cfg *Config) error {
	if v := strings.TrimSpace(os.Getenv("ENV")); v != "" {
		cfg.Env = v
	}
	if v := strings.TrimSpace(os.Getenv("TEMP_STORAGE_PATH")); v != "" {
		cfg.TempStoragePath = v
	}
	if v := strings.TrimSpace(os.Getenv("BOT_TOKEN")); v != "" {
		cfg.BotToken = v
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_ADDRESS")); v != "" {
		cfg.Redis.Address = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}

	if v := strings.TrimSpace(os.Getenv("ALLOWED_USER_IDS")); v != "" {
		ids, err := parseIDs(v)
		if err != nil {
			return fmt.Errorf("invalid ALLOWED_USER_IDS: %w", err)
		}
		cfg.AllowedUserIDs = ids
	}

	var err error
	if cfg.MaxConcurrentDownloads, err = envInt("MAX_CONCURRENT_DOWNLOADS", cfg.MaxConcurrentDownloads); err != nil {
		return err
	}
	if cfg.DownloadTimeoutSeconds, err = envInt("DOWNLOAD_TIMEOUT_SECONDS", cfg.DownloadTimeoutSeconds); err != nil {
		return err
	}
	if cfg.Cache.MemoryTTLSeconds, err = envInt("MEMORY_CACHE_TTL_SECONDS", cfg.Cache.MemoryTTLSeconds); err != nil {
		return err
	}
	if cfg.Cache.RedisTTLSeconds, err = envInt("REDIS_CACHE_TTL_SECONDS", cfg.Cache.RedisTTLSeconds); err != nil {
		return err
	}

	return nil
}

func parseIDs(s string) ([]int64, error) {
	parts := strings.Split(s, ",")
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a valid user id", p)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no user ids provided")
	}
	return ids, nil
}

func envInt(name string, current int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return current, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", name, err)
	}
	return n, nil
}

func (c *Config) validate() error {
	if strings.TrimSpace(c.BotToken) == "" {
		return fmt.Errorf("BOT_TOKEN is required (set it in .env or via environment variable)")
	}
	if len(c.AllowedUserIDs) == 0 {
		return fmt.Errorf("allowedUserIDs must contain at least one user id (set it in config.json or via ALLOWED_USER_IDS)")
	}
	for _, id := range c.AllowedUserIDs {
		if id <= 0 {
			return fmt.Errorf("invalid user id %d in allowedUserIDs", id)
		}
	}
	if strings.TrimSpace(c.Redis.Address) == "" {
		return fmt.Errorf("redis.address is required")
	}
	if c.MaxConcurrentDownloads <= 0 {
		return fmt.Errorf("maxConcurrentDownloads must be positive")
	}
	if c.DownloadTimeoutSeconds <= 0 {
		return fmt.Errorf("downloadTimeoutSeconds must be positive")
	}
	if c.Cache.MemoryTTLSeconds <= 0 || c.Cache.RedisTTLSeconds <= 0 {
		return fmt.Errorf("cache TTL values must be positive")
	}
	return nil
}
