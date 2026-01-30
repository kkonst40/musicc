package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/kkonst40/musicc/internal/utils"
)

type Config struct {
	Env             string      `json:"env"`
	TempStoragePath string      `json:"tempStoragePath"`
	BotToken        string      `json:"botToken"`
	Redis           RedisConfig `json:"redis"`
}

type RedisConfig struct {
	Address  string `json:"address"`
	Password string `json:"password"`
}

func New() (*Config, error) {
	currDir, err := utils.GetCurrentDir()
	if err != nil {
		return nil, err
	}

	file, err := os.Open(filepath.Join(currDir, "config.json"))
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.NewDecoder(file).Decode(&config); err != nil {
		return nil, err
	}

	return &config, nil
}
