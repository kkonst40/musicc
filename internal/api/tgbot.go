package api

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/service"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type TgBot struct {
	downloadService *service.Download
	tempStoragePath string
	botToken        string
	myID            int64
	api             *tgbotapi.BotAPI
	cache           *Cache
}

type AudioInfo struct {
	ID     string
	Title  string
	Artist string
}

func New(downloadService *service.Download, cfg *config.Config, currDir string) (*TgBot, error) {
	API, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		return nil, err
	}
	//API.Debug = true

	slog.Info("Authorized", "username", API.Self.UserName)

	return &TgBot{
		downloadService: downloadService,
		tempStoragePath: filepath.Join(currDir, cfg.TempStoragePath),
		botToken:        cfg.BotToken,
		myID:            cfg.MyID,
		api:             API,
		cache:           &Cache{Map: map[int64]C{}},
	}, nil
}

func (b *TgBot) Run() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := b.api.GetUpdatesChan(u)

	for update := range updates {
		message := update.Message
		if message == nil {
			continue
		}

		switch {
		case message.From.ID != b.myID:
			msg := tgbotapi.NewMessage(message.Chat.ID, "У вас нет доступа к этому боту.")
			b.api.Send(msg)

		case message.Command() == "start":
			slog.Debug("'Start' command")
			b.handleStartCmd(message)

		case message.Command() == "set":
			slog.Debug("'Set' command")
			b.handleSetCmd(message)

		case message.Audio != nil:
			if err := b.handleAudioRename(message); err != nil {
				slog.Error(err.Error())
				msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при скачивании.")
				b.api.Send(msg)
			}

		default:
			slog.Debug("Default request")
			if err := b.handleAudioDownload(message); err != nil {
				slog.Error(err.Error())
				msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при скачивании.")
				b.api.Send(msg)
			}
		}
	}
}

func (b *TgBot) handleAudioDownload(message *tgbotapi.Message) error {
	receivedText := strings.TrimSpace(message.Text)
	fields := strings.SplitN(receivedText, "\n", 3)

	if len(fields) == 0 {
		return fmt.Errorf("Empty message")
	}

	audioFilePath, _, err := b.downloadService.Download(fields[0])
	if err != nil {
		return err
	}

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}

	audioConfig := tgbotapi.NewAudio(
		message.Chat.ID,
		tgbotapi.FileReader{
			Name:   filepath.Base(audioFilePath),
			Reader: audioFile,
		},
	)

	//audioConfig.Title = audioInfo.Title
	//audioConfig.Performer = audioInfo.Artist

	if len(fields) > 1 {
		audioConfig.Title = fields[1]
	}
	if len(fields) > 2 {
		audioConfig.Performer = fields[2]
	}

	_, err = b.api.Send(audioConfig)
	if err != nil {
		audioFile.Close()
		return err
	}
	audioFile.Close()

	err = os.Remove(audioFilePath)
	if err != nil {
		return err
	}

	return nil
}

func (b *TgBot) handleStartCmd(message *tgbotapi.Message) {
	msg := tgbotapi.NewMessage(message.Chat.ID,
		"Использование:\n<URL>\n<Title>\n<Artist>")
	b.api.Send(msg)
}

func (b *TgBot) handleSetCmd(message *tgbotapi.Message) {
	args := message.CommandArguments()
	parts := strings.SplitN(args, "\n", 2)
	if len(parts) == 2 {
		b.cache.Add(message.From.ID, C{Title: parts[0], Artist: parts[1]})
	} else {
		b.api.Send(
			tgbotapi.NewMessage(message.Chat.ID, "Использование:\n/set\n<Title>\n<Artist>"),
		)
	}
}

func (b *TgBot) handleAudioRename(message *tgbotapi.Message) error {
	audio := message.Audio
	userID := message.From.ID

	cache, ok := b.cache.Get(userID)
	if !ok {
		audioConfig := tgbotapi.NewAudio(
			message.Chat.ID,
			tgbotapi.FileID(audio.FileID),
		)

		_, err := b.api.Send(audioConfig)
		if err != nil {
			return err
		}

		return nil
	}

	audioFilePath, err := b.downloadTgAudio(message.Audio)
	if err != nil {
		return err
	}

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}

	audioConfig := tgbotapi.NewAudio(
		message.Chat.ID,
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

	b.cache.Delete(userID)

	return nil
}

func (b *TgBot) downloadTgAudio(audio *tgbotapi.Audio) (string, error) {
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

	filename := filepath.Join(b.tempStoragePath, audio.FileName)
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
