package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/google/uuid"
	"github.com/kkonst40/musicc/internal/cache"
	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/model"
	"github.com/kkonst40/musicc/internal/service"
)

type TgBot struct {
	downloadService *service.Download
	tempStoragePath string
	api             *bot.Bot
	cache           cache.Cache
	botID           int64
	allowedUsers    map[int64]struct{}
	httpClient      *http.Client
	sem             chan struct{}
	wg              sync.WaitGroup
}

func New(downloadService *service.Download, infoCache cache.Cache, cfg *config.Config, baseDir string) (*TgBot, error) {
	allowed := make(map[int64]struct{}, len(cfg.AllowedUserIDs))
	for _, id := range cfg.AllowedUserIDs {
		allowed[id] = struct{}{}
	}

	maxConcurrent := cfg.MaxConcurrentDownloads
	if maxConcurrent <= 0 {
		maxConcurrent = 1
	}

	tempStoragePath := filepath.Join(baseDir, cfg.TempStoragePath)
	if err := os.MkdirAll(tempStoragePath, 0o755); err != nil {
		return nil, err
	}

	t := &TgBot{
		downloadService: downloadService,
		tempStoragePath: tempStoragePath,
		cache:           infoCache,
		allowedUsers:    allowed,
		httpClient:      &http.Client{Timeout: 2 * time.Minute},
		sem:             make(chan struct{}, maxConcurrent),
	}

	botAPI, err := bot.New(
		cfg.BotToken,
		bot.WithDefaultHandler(t.handleUpdate),
	)
	if err != nil {
		return nil, err
	}

	meCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	me, err := botAPI.GetMe(meCtx)
	cancel()
	if err != nil {
		return nil, fmt.Errorf("getMe error: %w", err)
	}

	slog.Info("Authorized", "username", me.Username, "id", me.ID)

	t.api = botAPI
	t.botID = me.ID

	return t, nil
}

const (
	DEFAULT_USE_MSG            = "Использование:\n<URL>\n<Title>\n<Artist>"
	SET_CMD_USE_MSG            = "Использование:\n/set\n<Title>\n<Artist>"
	ADDPLAYLIST_CMD_USE_MSG    = "Использование:\n/addplaylist #<Playlist1 name> #<Playlist2 name> ..."
	REMOVEPLAYLIST_CMD_USE_MSG = "Использование:\n/removeplaylist #<Playlist1 name> #<Playlist2 name> ..."
	BUSY_MSG                   = "Слишком много одновременных запросов, попробуйте позже."
)

type playlistOp string

const (
	playlistOpAdd    playlistOp = "add"
	playlistOpRemove playlistOp = "remove"
)

const maxPlaylistTags = 50

var (
	rePlaylistTag = regexp.MustCompile(`^#[\p{L}\p{N}_-]{1,32}$`)
	reSafeExt     = regexp.MustCompile(`^\.[a-z0-9]{1,5}$`)
)

func (b *TgBot) Run(ctx context.Context) {
	commands := []models.BotCommand{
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

	if _, err := b.api.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: commands}); err != nil {
		slog.Error("Failed to set bot commands", "error", err)
	}

	b.api.Start(ctx)
	b.wg.Wait()
}

func (b *TgBot) handleUpdate(ctx context.Context, _ *bot.Bot, update *models.Update) {
	message := update.Message
	if message == nil || message.From == nil {
		return
	}

	if _, ok := b.allowedUsers[message.From.ID]; !ok {
		slog.Warn("Ignoring message from unauthorized user", "userID", message.From.ID, "messageID", message.ID)
		return
	}

	cmd, args := parseCommand(message.Text)

	switch {
	case cmd == "start":
		slog.Debug("'Start' command", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, false, func(ctx context.Context) {
			if err := b.handleStartCmd(ctx, message); err != nil {
				slog.Error("'Start' command error", "messageID", message.ID, "error", err)
			}
		})

	case cmd == "set":
		slog.Debug("'Set' command", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, false, func(ctx context.Context) {
			if err := b.handleSetCmd(ctx, message, args); err != nil {
				slog.Error("'Set' command error", "messageID", message.ID, "error", err)
			}
		})

	case cmd == "addplaylist":
		slog.Debug("'Add playlist' command", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, false, func(ctx context.Context) {
			if err := b.handlePlaylist(ctx, message, playlistOpAdd); err != nil {
				slog.Error("Playlist adding error", "messageID", message.ID, "error", err)
				b.sendMessage(ctx, message.Chat.ID, "Ошибка при добавлении плейлиста.")
			}
		})

	case cmd == "removeplaylist":
		slog.Debug("'Remove playlist' command", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, false, func(ctx context.Context) {
			if err := b.handlePlaylist(ctx, message, playlistOpRemove); err != nil {
				slog.Error("Playlist removing error", "messageID", message.ID, "error", err)
				b.sendMessage(ctx, message.Chat.ID, "Ошибка при удалении плейлиста.")
			}
		})

	case message.Audio != nil:
		slog.Debug("Renaming audio", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, true, func(ctx context.Context) {
			if err := b.handleAudioRename(ctx, message); err != nil {
				slog.Error("Audio renaming error", "messageID", message.ID, "error", err)
				b.sendMessage(ctx, message.Chat.ID, "Ошибка при переименовании.")
			}
		})

	case message.Text != "":
		slog.Debug("Downloading audio", "userID", message.From.ID, "messageID", message.ID)
		b.runTask(ctx, message.Chat.ID, true, func(ctx context.Context) {
			if err := b.handleAudioDownload(ctx, message); err != nil {
				slog.Error("Audio downloading error", "messageID", message.ID, "error", err)
				b.sendMessage(ctx, message.Chat.ID, "Не удалось скачать аудио.")
			}
		})
	}
}

// parseCommand extracts a bot command and its arguments from message text.
// It supports both "/set Title\nArtist" and "/set\nTitle\nArtist" forms.
func parseCommand(text string) (cmd, args string) {
	if !strings.HasPrefix(text, "/") {
		return "", ""
	}

	i := 1
	for i < len(text) && text[i] != ' ' && text[i] != '\n' && text[i] != '\r' && text[i] != '\t' {
		i++
	}

	name := text[1:i]
	if at := strings.IndexByte(name, '@'); at >= 0 {
		name = name[:at]
	}

	if i < len(text) {
		args = strings.TrimLeft(text[i:], " \t\r\n")
	}

	return name, args
}

// runTask runs fn in a goroutine with panic recovery. Heavy tasks are limited
// by a semaphore; when it is full the user receives BUSY_MSG.
func (b *TgBot) runTask(ctx context.Context, chatID int64, heavy bool, fn func(context.Context)) {
	if heavy {
		select {
		case b.sem <- struct{}{}:
		default:
			slog.Warn("Too many concurrent tasks, rejecting request", "chatID", chatID)
			b.sendMessage(ctx, chatID, BUSY_MSG)
			return
		}
	}

	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		if heavy {
			defer func() {
				<-b.sem
			}()
		}
		defer func() {
			if r := recover(); r != nil {
				slog.Error("Panic in handler", "panic", r, "stack", string(debug.Stack()))
			}
		}()
		fn(ctx)
	}()
}

func (b *TgBot) sendMessage(ctx context.Context, chatID int64, text string) error {
	_, err := b.api.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   text,
	})
	if err != nil {
		slog.Error("Failed to send telegram message", "error", err)
	}
	return err
}

func (b *TgBot) handleStartCmd(ctx context.Context, message *models.Message) error {
	return b.sendMessage(ctx, message.Chat.ID, DEFAULT_USE_MSG)
}

func (b *TgBot) handleSetCmd(ctx context.Context, message *models.Message, args string) error {
	parts := strings.SplitN(args, "\n", 2)
	if len(parts) != 2 {
		return b.sendMessage(ctx, message.Chat.ID, SET_CMD_USE_MSG)
	}

	title := strings.TrimSpace(parts[0])
	artist := strings.TrimSpace(parts[1])
	if title == "" || artist == "" {
		return b.sendMessage(ctx, message.Chat.ID, SET_CMD_USE_MSG)
	}

	if err := b.cache.Set(message.From.ID, &model.Info{Title: title, Artist: artist}); err != nil {
		slog.Error("Cache set error", "userID", message.From.ID, "error", err)
		return b.sendMessage(ctx, message.Chat.ID, "Не удалось сохранить данные трека.")
	}

	return b.sendMessage(ctx, message.Chat.ID, "Данные трека сохранены. Отправьте аудио для переименования.")
}

func (b *TgBot) handleAudioDownload(ctx context.Context, message *models.Message) error {
	receivedText := strings.TrimSpace(message.Text)
	if receivedText == "" {
		return b.sendMessage(ctx, message.Chat.ID, DEFAULT_USE_MSG)
	}

	fields := strings.SplitN(receivedText, "\n", 3)
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}

	url := fields[0]
	if !service.IsYoutubeVideoURL(url) {
		return b.sendMessage(ctx, message.Chat.ID, "Некорректная ссылка.\n\n"+DEFAULT_USE_MSG)
	}

	audioFilePath, err := b.downloadService.Download(ctx, url)
	if err != nil {
		return err
	}
	defer os.Remove(audioFilePath)

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}
	defer audioFile.Close()

	audioConfig := &bot.SendAudioParams{
		ChatID: message.Chat.ID,
		Audio: &models.InputFileUpload{
			Filename: filepath.Base(audioFilePath),
			Data:     audioFile,
		},
	}

	if len(fields) > 1 && fields[1] != "" {
		audioConfig.Title = fields[1]
	}
	if len(fields) > 2 && fields[2] != "" {
		audioConfig.Performer = fields[2]
	}

	_, err = b.api.SendAudio(ctx, audioConfig)
	return err
}

func (b *TgBot) handleAudioRename(ctx context.Context, message *models.Message) error {
	audio := message.Audio
	userID := message.From.ID

	info, err := b.cache.Get(userID)
	if err != nil {
		slog.Warn("Cache get error", "userID", userID, "error", err)
	}
	if info == nil {
		return b.sendMessage(ctx, message.Chat.ID, "Нет данных для переименования. Сначала задайте название и исполнителя командой /set.")
	}

	audioFilePath, err := b.downloadTgAudio(ctx, audio)
	if err != nil {
		return err
	}
	defer os.Remove(audioFilePath)

	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		return err
	}
	defer audioFile.Close()

	audioConfig := &bot.SendAudioParams{
		ChatID: message.Chat.ID,
		Audio: &models.InputFileUpload{
			Filename: filepath.Base(audioFilePath),
			Data:     audioFile,
		},
		Title:     info.Title,
		Performer: info.Artist,
		Duration:  audio.Duration,
		Caption:   message.Caption,
	}

	if _, err = b.api.SendAudio(ctx, audioConfig); err != nil {
		return err
	}

	if err := b.cache.Delete(userID); err != nil {
		slog.Warn("Cache delete error", "userID", userID, "error", err)
	}

	return nil
}

func (b *TgBot) handlePlaylist(ctx context.Context, message *models.Message, op playlistOp) error {
	msgToEdit := message.ReplyToMessage
	if msgToEdit == nil {
		return b.sendMessage(ctx, message.Chat.ID, playlistUsage(op))
	}

	if msgToEdit.From == nil || msgToEdit.From.ID != b.botID {
		return b.sendMessage(ctx, message.Chat.ID, "Изменять можно только сообщения бота.")
	}

	if msgToEdit.Audio == nil && msgToEdit.Document == nil && msgToEdit.Video == nil &&
		msgToEdit.Voice == nil && msgToEdit.Animation == nil && len(msgToEdit.Photo) == 0 {
		return b.sendMessage(ctx, message.Chat.ID, "Ответьте на аудио-сообщение бота, чтобы изменить его плейлисты.")
	}

	playlists := make(map[string]struct{})
	for _, pl := range strings.Fields(msgToEdit.Caption) {
		playlists[pl] = struct{}{}
	}

	var invalid []string
	for plCandidate := range strings.FieldsSeq(message.Text) {
		if !strings.HasPrefix(plCandidate, "#") {
			continue
		}
		if !rePlaylistTag.MatchString(plCandidate) {
			invalid = append(invalid, plCandidate)
			continue
		}

		switch op {
		case playlistOpAdd:
			playlists[plCandidate] = struct{}{}
		case playlistOpRemove:
			delete(playlists, plCandidate)
		}
	}

	if len(invalid) > 0 {
		return b.sendMessage(
			ctx,
			message.Chat.ID,
			fmt.Sprintf("Некорректные названия плейлистов: %s\nИспользуйте #имя (буквы, цифры, _, -, до 32 символов).", strings.Join(invalid, " ")),
		)
	}
	if len(playlists) > maxPlaylistTags {
		return b.sendMessage(
			ctx,
			message.Chat.ID,
			fmt.Sprintf("Слишком много плейлистов (максимум %d).", maxPlaylistTags),
		)
	}

	result := make([]string, 0, len(playlists))
	for pl := range playlists {
		result = append(result, pl)
	}
	sort.Strings(result)

	_, err := b.api.EditMessageCaption(ctx, &bot.EditMessageCaptionParams{
		ChatID:    msgToEdit.Chat.ID,
		MessageID: msgToEdit.ID,
		Caption:   strings.Join(result, " "),
	})
	return err
}

func playlistUsage(op playlistOp) string {
	if op == playlistOpRemove {
		return REMOVEPLAYLIST_CMD_USE_MSG
	}
	return ADDPLAYLIST_CMD_USE_MSG
}

func (b *TgBot) downloadTgAudio(ctx context.Context, audio *models.Audio) (string, error) {
	file, err := b.api.GetFile(ctx, &bot.GetFileParams{FileID: audio.FileID})
	if err != nil {
		return "", err
	}

	url := b.api.FileDownloadLink(file)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("telegram file download failed: status %d", resp.StatusCode)
	}

	ext := strings.ToLower(filepath.Ext(filepath.Base(audio.FileName)))
	if !reSafeExt.MatchString(ext) {
		ext = ".mp3"
	}
	filename := filepath.Join(b.tempStoragePath, uuid.NewString()+ext)

	outFile, err := os.Create(filename)
	if err != nil {
		return "", err
	}

	if _, err := io.Copy(outFile, resp.Body); err != nil {
		outFile.Close()
		os.Remove(filename)
		return "", err
	}
	if err := outFile.Close(); err != nil {
		os.Remove(filename)
		return "", err
	}

	return filename, nil
}
