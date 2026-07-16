package api

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kkonst40/musicc/internal/cache"
	memcache "github.com/kkonst40/musicc/internal/cache/memory"
	rediscache "github.com/kkonst40/musicc/internal/cache/redis"
	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/model"
	"github.com/kkonst40/musicc/internal/service"
	"github.com/redis/go-redis/v9"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type TgBot struct {
	downloadService *service.Download
	tempStoragePath string
	botToken        string
	bot             *tgbotapi.BotAPI
	cache           cache.Cache
	botID           int64
}

func New(downloadService *service.Download, cfg *config.Config, currDir string) (*TgBot, error) {
	API, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		return nil, err
	}

	//API.Debug = true

	slog.Info("Authorized", "username", API.Self.UserName)
	l1Cache := memcache.New(2 * time.Minute)
	l2Cache := rediscache.New(
		redis.NewClient(
			&redis.Options{
				Addr:     cfg.Redis.Address,
				Password: cfg.Redis.Password,
			},
		),
	)
	cache := cache.NewTwoLevelCache(l1Cache, l2Cache)

	return &TgBot{
		downloadService: downloadService,
		tempStoragePath: filepath.Join(currDir, cfg.TempStoragePath),
		botToken:        cfg.BotToken,
		bot:             API,
		cache:           cache,
		botID:           API.Self.ID,
	}, nil
}

const (
	DEFAULT_USE_MSG            = "Использование:\n<URL>\n<Title>\n<Artist>"
	SET_CMD_USE_MSG            = "Использование:\n/set\n<Title>\n<Artist>"
	ADDPLAYLIST_CMD_USE_MSG    = "Использование:\n/addplaylist #<Playlist1 name> #<Playlist2 name> ..."
	REMOVEPLAYLIST_CMD_USE_MSG = "Использование:\n/removeplaylist #<Playlist1 name> #<Playlist2 name> ..."
)

func (b *TgBot) Run() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := b.bot.GetUpdatesChan(u)

	commands := []tgbotapi.BotCommand{
		{
			Command:     "start",
			Description: "Запустить бота",
		},
		{
			Command:     "set",
			Description: "Задать данные трека. " + SET_CMD_USE_MSG,
		},
		{
			Command:     "addplaylist",
			Description: "Добавить трек в плейлист. " + ADDPLAYLIST_CMD_USE_MSG,
		},
		{
			Command:     "removeplaylist",
			Description: "Убрать трек из плейлиста. " + REMOVEPLAYLIST_CMD_USE_MSG,
		},
	}

	setCommandsConfig := tgbotapi.NewSetMyCommands(commands...)

	_, err := b.bot.Request(setCommandsConfig)
	if err != nil {
		panic("Ошибка при установке меню команд")
	}

	for update := range updates {
		message := update.Message
		if message == nil {
			continue
		}

		switch {
		case message.Command() == "start":
			slog.Debug("'Start' command", "userID", message.From.ID, "messageID", message.MessageID)
			go b.handleStartCmd(message)

		case message.Command() == "set":
			slog.Debug("'Set' command", "userID", message.From.ID, "messageID", message.MessageID)
			go b.handleSetCmd(message)

		case message.Command() == "addplaylist":
			slog.Debug("'Add playlist' command", "userID", message.From.ID, "messageID", message.MessageID)
			go func() {
				if err := b.handlePlaylist(message, "add"); err != nil {
					slog.Error("Playlist adding error", "messageID", message.MessageID, "error", err.Error())
					msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при добавлении плейлиста.")
					b.bot.Send(msg)
				}
			}()

		case message.Command() == "removeplaylist":
			slog.Debug("'Remove playlist' command", "userID", message.From.ID, "messageID", message.MessageID)
			go func() {
				if err := b.handlePlaylist(message, "remove"); err != nil {
					slog.Error("Playlist removing error", "messageID", message.MessageID, "error", err.Error())
					msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при удалении плейлиста.")
					b.bot.Send(msg)
				}
			}()

		case message.Audio != nil:
			slog.Debug("Renaming audio", "userID", message.From.ID, "messageID", message.MessageID)
			go func() {
				if err := b.handleAudioRename(message); err != nil {
					slog.Error("Audio renaming error", "messageID", message.MessageID, "error", err.Error())
					msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при скачивании.")
					b.bot.Send(msg)
				}
			}()

		default:
			slog.Debug("Downloading audio", "userID", message.From.ID, "messageID", message.MessageID)
			go func() {
				if err := b.handleAudioDownload(message); err != nil {
					slog.Error("Audio downloading error", "messageID", message.MessageID, "error", err.Error())
					msg := tgbotapi.NewMessage(message.Chat.ID, "Ошибка при скачивании.")
					b.bot.Send(msg)
				}
			}()
		}
	}
}

func (b *TgBot) handleAudioDownload(message *tgbotapi.Message) error {
	receivedText := strings.TrimSpace(message.Text)
	fields := strings.SplitN(receivedText, "\n", 3)

	if len(fields) == 0 {
		return fmt.Errorf("empty message")
	}

	audioFilePath, _, err := b.downloadService.Download(fields[0])
	if err != nil {
		return err
	}
	defer os.Remove(audioFilePath)

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}
	defer audioFile.Close()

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

	_, err = b.bot.Send(audioConfig)
	if err != nil {
		return err
	}

	return nil
}

func (b *TgBot) handleStartCmd(message *tgbotapi.Message) {
	msg := tgbotapi.NewMessage(message.Chat.ID, DEFAULT_USE_MSG)
	b.bot.Send(msg)
}

func (b *TgBot) handleSetCmd(message *tgbotapi.Message) {
	args := message.CommandArguments()
	parts := strings.SplitN(args, "\n", 2)
	if len(parts) == 2 {
		b.cache.Set(message.From.ID, &model.Info{Title: parts[0], Artist: parts[1]})
	} else {
		b.bot.Send(tgbotapi.NewMessage(message.Chat.ID, SET_CMD_USE_MSG))
	}
}

func (b *TgBot) handleAudioRename(message *tgbotapi.Message) error {
	audio := message.Audio
	userID := message.From.ID

	cache, err := b.cache.Get(userID)
	if err != nil {
		return err
	}

	if cache == nil {
		audioConfig := tgbotapi.NewAudio(
			message.Chat.ID,
			tgbotapi.FileID(audio.FileID),
		)

		_, err := b.bot.Send(audioConfig)
		if err != nil {
			return err
		}

		return nil
	}

	audioFilePath, err := b.downloadTgAudio(message.Audio)
	if err != nil {
		return err
	}
	defer os.Remove(audioFilePath)

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}
	defer audioFile.Close()

	audioConfig := tgbotapi.NewAudio(
		message.Chat.ID,
		tgbotapi.FileReader{
			Name:   filepath.Base(audioFilePath),
			Reader: audioFile,
		},
	)

	audioConfig.Title = cache.Title
	audioConfig.Performer = cache.Artist

	_, err = b.bot.Send(audioConfig)
	if err != nil {
		return err
	}

	b.cache.Delete(userID)

	return nil
}

func (b *TgBot) handlePlaylist(message *tgbotapi.Message, opType string) error {
	msgToEdit := message.ReplyToMessage
	if msgToEdit == nil {
		switch opType {
		case "add":
			b.bot.Send(tgbotapi.NewMessage(message.Chat.ID, ADDPLAYLIST_CMD_USE_MSG))
		case "remove":
			b.bot.Send(tgbotapi.NewMessage(message.Chat.ID, REMOVEPLAYLIST_CMD_USE_MSG))
		}

		return nil
	}

	if msgToEdit.From.ID != b.botID {
		return fmt.Errorf("not mine")
	}

	existingPlaylists := strings.Fields(msgToEdit.Caption)
	playlists := make(map[string]struct{}, len(existingPlaylists))

	for _, pl := range existingPlaylists {
		playlists[pl] = struct{}{}
	}

	for plCandidate := range strings.FieldsSeq(message.Text) {
		if plCandidate[0] != '#' {
			continue
		}

		switch opType {
		case "add":
			playlists[plCandidate] = struct{}{}
		case "remove":
			delete(playlists, plCandidate)
		}
	}

	result := make([]string, 0, len(playlists))
	for pl := range playlists {
		result = append(result, pl)
	}
	sort.Strings(result)

	edit := tgbotapi.NewEditMessageCaption(
		msgToEdit.Chat.ID,
		msgToEdit.MessageID,
		strings.Join(result, " "),
	)

	_, err := b.bot.Send(edit)
	return err
}

func (b *TgBot) downloadTgAudio(audio *tgbotapi.Audio) (string, error) {
	file, err := b.bot.GetFile(tgbotapi.FileConfig{FileID: audio.FileID})
	if err != nil {
		return "", err
	}

	url := file.Link(b.bot.Token)

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	filename := filepath.Join(b.tempStoragePath, filepath.Base(audio.FileName))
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
