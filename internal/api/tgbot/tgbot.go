package tgbot

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/services/download"
	"github.com/kkonst40/musicc/internal/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type TgBot struct {
	tempStoragePath string
	downloadService *download.Download
	botToken        string
	myID            int64
	api             *tgbotapi.BotAPI
	logger          *slog.Logger
}

type AudioInfo struct {
	ID     string
	Title  string
	Artist string
}

type Cache struct {
	Title  string
	Artist string
}

func New(downloadService *download.Download, logger *slog.Logger, config *config.Config) *TgBot {
	var err error
	var bot TgBot

	bot.tempStoragePath = config.TempStoragePath
	bot.logger = logger
	bot.myID = config.MyID
	bot.botToken = config.BotToken
	bot.downloadService = downloadService

	bot.api, err = tgbotapi.NewBotAPI(bot.botToken)
	if err != nil {
		bot.logger.Error(err.Error())
		panic(err)
	}

	bot.api.Debug = true
	bot.logger.Info("Authorized", "username", bot.api.Self.UserName)

	return &bot
}

func (bot *TgBot) Run() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.api.GetUpdatesChan(u)
	var cache *Cache

	for update := range updates {
		if update.Message == nil {
			continue
		}

		user := update.Message.From
		chatID := update.Message.Chat.ID

		if user.ID != bot.myID {
			msg := tgbotapi.NewMessage(chatID, "У вас нет доступа к этому боту.")
			bot.api.Send(msg)
			continue
		}

		if update.Message.Command() == "start" {
			msg := tgbotapi.NewMessage(chatID,
				"Использование:\n<URL>\n<Title>\n<Artist>")
			bot.api.Send(msg)
			continue
		}

		if update.Message.Command() == "set" {
			args := update.Message.CommandArguments()
			parts := strings.SplitN(args, "\n", 2)
			if len(parts) == 2 {
				cache = &Cache{Title: parts[0], Artist: parts[1]}
				bot.logger.Debug("", "current cache", cache)
			} else {
				bot.api.Send(tgbotapi.NewMessage(update.Message.Chat.ID,
					"Использование:\n/set\n<Title>\n<Artist>"))
			}
			continue
		}

		if update.Message.Audio != nil {
			err := bot.renameAudio(&update, cache)
			if err != nil {
				bot.logger.Error(err.Error())
			}
			cache = nil
			continue
		}

		receivedText := strings.TrimSpace(update.Message.Text)
		fields := strings.SplitN(receivedText, "\n", 3)

		if len(fields) == 0 {
			continue
		}

		audioFilePath, audioInfo, err := bot.downloadService.Download(fields[0])
		if err != nil {
			bot.logger.Error(err.Error())
			msg := tgbotapi.NewMessage(chatID, "Ошибка при скачивании.")
			bot.api.Send(msg)
			continue
		}

		audioFile, err := os.Open(audioFilePath)
		if err != nil {
			bot.logger.Error(err.Error())
		}

		audioConfig := tgbotapi.NewAudio(
			chatID,
			tgbotapi.FileReader{
				Name:   filepath.Base(audioFilePath),
				Reader: audioFile,
			},
		)

		audioConfig.Title = audioInfo.Title
		audioConfig.Performer = audioInfo.Artist

		if len(fields) > 1 {
			audioConfig.Title = fields[1]
		}
		if len(fields) > 2 {
			audioConfig.Performer = fields[2]
		}

		_, err = bot.api.Send(audioConfig)
		if err != nil {
			audioFile.Close()
			bot.logger.Error(err.Error())
		}
		audioFile.Close()

		err = os.Remove(audioFilePath)
		if err != nil {
			bot.logger.Error(err.Error())
		}
	}
}

func (b *TgBot) renameAudio(update *tgbotapi.Update, cache *Cache) error {
	audio := update.Message.Audio

	if cache == nil {
		audioConfig := tgbotapi.NewAudio(
			update.Message.Chat.ID,
			tgbotapi.FileID(audio.FileID),
		)

		_, err := b.api.Send(audioConfig)
		if err != nil {
			return err
		}

		return nil
	} else {
		audioFilePath, err := b.downloadAudio(update.Message.Audio)
		if err != nil {
			return err
		}

		audioFile, err := os.Open(audioFilePath)
		if err != nil {
			return err
		}

		audioConfig := tgbotapi.NewAudio(
			update.Message.Chat.ID,
			tgbotapi.FileReader{
				Name:   filepath.Base(audioFilePath),
				Reader: audioFile,
			},
		)

		audioConfig.Title = cache.Title
		audioConfig.Performer = cache.Artist

		_, err = b.api.Send(audioConfig)
		if err != nil {
			return err
		}

		err = os.Remove(audioFilePath)
		if err != nil {
			return err
		}

		return nil
	}
}

func (b *TgBot) downloadAudio(audio *tgbotapi.Audio) (string, error) {
	dir, err := utils.GetCurrentDir()
	if err != nil {
		return "", err
	}

	file, err := b.api.GetFile(tgbotapi.FileConfig{FileID: audio.FileID})
	if err != nil {
		return "", err
	}

	url := file.Link(b.api.Token)

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	filename := filepath.Join(dir, audio.FileName)
	outFile, err := os.Create(filename)
	if err != nil {
		return "", err
	}
	defer outFile.Close()

	_, err = io.Copy(outFile, resp.Body)
	if err != nil {
		return "", err
	}

	return filename, nil
}
