package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kkonst40/musicc/internal/config"
)

var reVideo = regexp.MustCompile(`^(?:https?://)?(?:(?:www|m|music)\.)?(?:youtube\.com/(?:watch\?(?:.*&)?v=|embed/|v/|shorts/|live/)|youtu\.be/)([A-Za-z0-9_-]{11})(?:[?&#]\S*)?$`)

type Download struct {
	tempStoragePath string
	ytdlp           string
	timeout         time.Duration
}

func New(cfg *config.Config, baseDir string) (*Download, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("ffmpeg not found in PATH")
	}

	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return nil, fmt.Errorf("yt-dlp not found in PATH")
	}

	fullTempStoragePath := filepath.Join(baseDir, cfg.TempStoragePath)
	if err := os.MkdirAll(fullTempStoragePath, 0o755); err != nil {
		return nil, err
	}

	d := &Download{
		tempStoragePath: fullTempStoragePath,
		ytdlp:           "yt-dlp",
		timeout:         cfg.DownloadTimeout(),
	}

	// Remove leftovers from previous runs.
	if err := d.CleanTempStorage(0); err != nil {
		slog.Warn("Failed to clean temp storage on startup", "error", err)
	}

	return d, nil
}

// CleanTempStorage removes files older than maxAge from the temp storage.
// A non-positive maxAge removes all files.
func (d *Download) CleanTempStorage(maxAge time.Duration) error {
	entries, err := os.ReadDir(d.tempStoragePath)
	if err != nil {
		return err
	}

	now := time.Now()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if maxAge > 0 && now.Sub(info.ModTime()) < maxAge {
			continue
		}
		if err := os.Remove(filepath.Join(d.tempStoragePath, entry.Name())); err != nil {
			slog.Warn("Failed to remove temp file", "file", entry.Name(), "error", err)
		}
	}
	return nil
}

// StartCleaner runs periodic temp storage cleanup until ctx is canceled.
func (d *Download) StartCleaner(ctx context.Context, interval, maxAge time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := d.CleanTempStorage(maxAge); err != nil {
					slog.Warn("Failed to clean temp storage", "error", err)
				}
			}
		}
	}()
}

func (d *Download) Download(ctx context.Context, rawURL string) (string, error) {
	url := strings.TrimSpace(rawURL)
	if !IsYoutubeVideoURL(url) {
		return "", errors.New("URL is not a valid YouTube video URL")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "https://" + url
	}

	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()

	id := uuid.New()
	outputFileString := fmt.Sprintf("musicc_%s.mp3", id)
	outputPath := filepath.Join(d.tempStoragePath, outputFileString)

	cmd := exec.CommandContext(
		ctx,
		d.ytdlp,
		"--no-playlist",
		"--no-progress",
		"-x", url,
		"-o", outputPath,
		"--audio-quality", "0",
		"--audio-format", "mp3",
	)

	var out bytes.Buffer
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		d.removeTempFiles(id.String())
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("yt-dlp timed out: %w", ctx.Err())
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("yt-dlp error: %w (stderr: %s)", err, out.String())
	}

	if _, err := os.Stat(outputPath); err != nil {
		d.removeTempFiles(id.String())
		return "", fmt.Errorf("expected output file not found: %w", err)
	}

	return outputPath, nil
}

func (d *Download) removeTempFiles(id string) {
	matches, err := filepath.Glob(filepath.Join(d.tempStoragePath, fmt.Sprintf("musicc_%s*", id)))
	if err != nil {
		return
	}
	for _, match := range matches {
		if err := os.Remove(match); err != nil {
			slog.Warn("Failed to remove temp file", "file", match, "error", err)
		}
	}
}

func IsYoutubeVideoURL(url string) bool {
	return reVideo.MatchString(url)
}
