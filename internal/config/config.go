package config

import (
	"encoding/json"
	"log/slog"
	"os"
)

type Config struct {
	TempStoragePath string `json:"tempStoragePath"`
	MyID            int64  `json:"myId"`
	BotToken        string `json:"botToken"`
}

func New(logger *slog.Logger) *Config {
	file, err := os.ReadFile("secrets.json")
	if err != nil {
		logger.Error(err.Error())
		panic(err)
	}

	var config Config
	err = json.Unmarshal(file, &config)
	if err != nil {
		logger.Error(err.Error())
		panic(err)
	}

	config.TempStoragePath = "tempstorage"

	return &config
}
