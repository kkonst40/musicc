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

var (
	reVideo    = regexp.MustCompile(`^(https?:\/\/)?(www\.)?(youtube\.com|youtu\.be)\/(watch\?v=|embed\/|v\/|shorts\/)?([a-zA-Z0-9_-]{11})(\S*)?$`)
	rePlaylist = regexp.MustCompile(`^(https?:\/\/)?(www\.)?(youtube\.com)\/(playlist|watch)\?(.*&)?list=([a-zA-Z0-9_-]+)(&.*)?$`)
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
	if err := checkFFmpeg(filepath.Join(currDir, "bin")); err != nil {
		return nil, err
	}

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

func checkFFmpeg(searchDir string) error {
	_, err := exec.LookPath("ffmpeg")
	if err == nil {
		return nil
	}

	execName := "ffmpeg"
	if runtime.GOOS == "windows" {
		execName = "ffmpeg.exe"
	}

	ffmpegPath := filepath.Join(searchDir, execName)

	info, err := os.Stat(ffmpegPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("ffmpeg not found in the PATH or in folder %s", searchDir)
		}
		return err
	}

	if info.IsDir() {
		return fmt.Errorf("ffmpeg in %s folder is not an executable file", searchDir)
	}

	return nil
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
		return nil, fmt.Errorf("yt-dlp error: %w (stderr: %s)", err, out.String())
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
		return "", nil, fmt.Errorf("URL is not valid")
	}

	//audioInfo, err := d.GetVideoInfo(url)
	//if err != nil {
	//	return "", nil, err
	//}

	ID := uuid.New()
	outputFileString := fmt.Sprintf("musicc_%s.mp3", ID)

	cmd := exec.Command(
		d.ytdlpPath,
		"-x", url,
		"-o", outputFileString,
		"--paths", d.tempStoragePath,
		"--audio-quality", "0",
		"--audio-format", "mp3",
	)

	var out bytes.Buffer
	cmd.Stderr = &out

	err := cmd.Run()
	if err != nil {
		return "", nil, fmt.Errorf("yt-dlp error: %w (stderr: %s)", err, out.String())
	}

	return filepath.Join(d.tempStoragePath, outputFileString), nil, nil
}

func IsYoutubeVideoURL(url string) bool {
	return reVideo.MatchString(url)
}

func IsYoutubePlaylistURL(url string) bool {
	return rePlaylist.MatchString(url)
}
