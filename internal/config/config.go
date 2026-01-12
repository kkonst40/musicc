package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/kkonst40/musicc/internal/utils"
)

type Config struct {
	Env             string `json:"env"`
	TempStoragePath string `json:"tempStoragePath"`
	MyID            int64  `json:"myId"`
	BotToken        string `json:"botToken"`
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
