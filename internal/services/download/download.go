package download

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/kkonst40/musicc/internal/config"
	"github.com/kkonst40/musicc/internal/utils"
)

type AudioInfo struct {
	ID     string
	Title  string
	Artist string
}

type Download struct {
	tempStoragePath string
	logger          *slog.Logger
}

func New(logger *slog.Logger, config *config.Config) *Download {
	return &Download{
		tempStoragePath: config.TempStoragePath,
		logger:          logger,
	}
}

func (d *Download) GetVideoInfo(url string) (*AudioInfo, error) {
	dir, err := utils.GetCurrentDir()
	if err != nil {
		return nil, err
	}

	d.logger.Debug("FROM GETVIDEOINFO ----- " + dir)

	var ytdlpPath string
	switch runtime.GOOS {
	case "windows":
		ytdlpPath = filepath.Join(dir, "bin", "yt-dlp.exe")
	case "linux":
		ytdlpPath = filepath.Join(dir, "bin", "yt-dlp")
	}

	d.logger.Debug("FROM GETVIDEOINFO ----- " + ytdlpPath)

	cmd := exec.Command(ytdlpPath,
		"--skip-download",
		"--print", "%(id)s",
		"--print", "%(title)s",
		"--print", "%(uploader)s",
		url,
	)

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err = cmd.Run()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 {
		return nil, errors.New("unexpected output format")
	}

	audioInfo := &AudioInfo{
		ID:     lines[0],
		Title:  lines[1],
		Artist: lines[2],
	}

	d.logger.Debug("FROM GETVIDEOINFO -----" + lines[0])
	d.logger.Debug("FROM GETVIDEOINFO -----" + lines[1])
	d.logger.Debug("FROM GETVIDEOINFO -----" + lines[2])

	return audioInfo, nil
}

func (d *Download) Download(url string) (string, *AudioInfo, error) {
	if !IsYoutubeVideoURL(url) {
		return "", nil, errors.New("URL is not valid")
	}

	audioInfo, err := d.GetVideoInfo(url)
	if err != nil {
		return "", nil, err
	}

	dir, err := utils.GetCurrentDir()
	if err != nil {
		return "", nil, err
	}

	var ytdlpPath string
	switch runtime.GOOS {
	case "windows":
		ytdlpPath = filepath.Join(dir, "bin", "yt-dlp.exe")
	case "linux":
		ytdlpPath = filepath.Join(dir, "bin", "yt-dlp")
	}

	outputPath := filepath.Join(dir, d.tempStoragePath)
	cmd := exec.Command(
		ytdlpPath,
		"-x", url,
		"-o", "musicc_%(id)s.%(ext)s",
		"--paths", outputPath,
		"--audio-quality", "0",
		"--audio-format", "mp3",
	)

	err = cmd.Run()
	if err != nil {
		return "", nil, err
	}

	return filepath.Join(dir, d.tempStoragePath, fmt.Sprintf("musicc_%v.mp3", audioInfo.ID)), audioInfo, nil
}

func IsYoutubeVideoURL(url string) bool {
	// Регулярное выражение для проверки ссылки на видео YouTube
	// Поддерживает разные форматы:
	// - https://www.youtube.com/watch?v=dQw4w9WgXcQ
	// - https://youtu.be/dQw4w9WgXcQ
	// - с дополнительными параметрами (&list=...)
	pattern := `^(https?:\/\/)?(www\.)?(youtube\.com|youtu\.be)\/(watch\?v=|embed\/|v\/|shorts\/)?([a-zA-Z0-9_-]{11})(\S*)?$`
	re := regexp.MustCompile(pattern)
	return re.MatchString(url)
}

func IsYoutubePlaylistURL(url string) bool {
	// Регулярное выражение для проверки ссылки на плейлист YouTube
	// Примеры:
	// - https://www.youtube.com/playlist?list=PLx0sYbCqOb8TBPRdmBHs5Iftvv9TPboYG
	pattern := `^(https?:\/\/)?(www\.)?(youtube\.com)\/(playlist|watch)\?(.*&)?list=([a-zA-Z0-9_-]+)(&.*)?$`
	re := regexp.MustCompile(pattern)
	return re.MatchString(url)
}
