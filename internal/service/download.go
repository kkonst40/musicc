package service

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/google/uuid"
	"github.com/kkonst40/musicc/internal/config"
)

type AudioInfo struct {
	ID     string
	Title  string
	Artist string
}

type Download struct {
	tempStoragePath string
	ytdlpPath       string
}

func New(cfg *config.Config, currDir string) (*Download, error) {
	var fullYtdlpPath string
	switch runtime.GOOS {
	case "windows":
		fullYtdlpPath = filepath.Join(currDir, "bin", "yt-dlp.exe")
	case "linux":
		fullYtdlpPath = filepath.Join(currDir, "bin", "yt-dlp")
	default:
		return nil, fmt.Errorf("unexpected OS")
	}

	fullTempStoragePath := filepath.Join(currDir, cfg.TempStoragePath)
	err := os.MkdirAll(fullTempStoragePath, 0755)
	if err != nil {
		return nil, err
	}

	return &Download{
		tempStoragePath: fullTempStoragePath,
		ytdlpPath:       fullYtdlpPath,
	}, nil
}

func (d *Download) GetVideoInfo(url string) (*AudioInfo, error) {
	cmd := exec.Command(d.ytdlpPath,
		"--skip-download",
		"--print", "%(id)s",
		"--print", "%(title)s",
		"--print", "%(uploader)s",
		url,
	)

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()
	if err != nil {
		slog.Debug("running command", "error", err.Error())
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 {
		return nil, fmt.Errorf("unexpected output format")
	}

	audioInfo := &AudioInfo{
		ID:     lines[0],
		Title:  lines[1],
		Artist: lines[2],
	}

	slog.Debug("GETVIDEOINFO -----", "ID", lines[0])
	slog.Debug("GETVIDEOINFO -----", "Title", lines[1])
	slog.Debug("GETVIDEOINFO -----", "Artist", lines[2])

	return audioInfo, nil
}

func (d *Download) Download(url string) (string, *AudioInfo, error) {
	if !IsYoutubeVideoURL(url) {
		slog.Debug("not a video")
		return "", nil, fmt.Errorf("URL is not valid")
	}

	//audioInfo, err := d.GetVideoInfo(url)
	//if err != nil {
	//	slog.Debug("getting video info", "error", err)
	//	return "", nil, err
	//}

	ID := uuid.New()
	outputFileString := fmt.Sprintf("musicc_%v.mp3", ID)

	cmd := exec.Command(
		d.ytdlpPath,
		"-x", url,
		"-o", outputFileString,
		//"-o", "musicc_%(id)s.%(ext)s",
		"--paths", d.tempStoragePath,
		"--audio-quality", "0",
		"--audio-format", "mp3",
	)

	err := cmd.Run()
	if err != nil {
		slog.Debug("command running", "error", err)
		return "", nil, err
	}

	return filepath.Join(d.tempStoragePath, outputFileString), nil, nil
}

func IsYoutubeVideoURL(url string) bool {
	pattern := `^(https?:\/\/)?(www\.)?(youtube\.com|youtu\.be)\/(watch\?v=|embed\/|v\/|shorts\/)?([a-zA-Z0-9_-]{11})(\S*)?$`
	re := regexp.MustCompile(pattern)
	return re.MatchString(url)
}

func IsYoutubePlaylistURL(url string) bool {
	pattern := `^(https?:\/\/)?(www\.)?(youtube\.com)\/(playlist|watch)\?(.*&)?list=([a-zA-Z0-9_-]+)(&.*)?$`
	re := regexp.MustCompile(pattern)
	return re.MatchString(url)
}
