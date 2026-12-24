package downloader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"lucia/internal/config"
)

var urlPattern = regexp.MustCompile(`https?://[^\s<>"]+`)

// MediaType distinguishes between video and audio-only downloads.
type MediaType string

const (
	MediaVideo MediaType = "video"
	MediaAudio MediaType = "audio"
)

// Result represents a downloaded media file ready to be sent to WhatsApp.
// Callers must always invoke Cleanup once the file has been uploaded.
type Result struct {
	FilePath       string
	FileName       string
	SizeBytes      int64
	MediaType      MediaType
	SendAsDocument bool
	tempDir        string
}

// Cleanup removes the temporary directory holding the downloaded video.
func (r Result) Cleanup() {
	if r.tempDir != "" {
		_ = os.RemoveAll(r.tempDir)
	}
}

// Downloader safely wraps yt-dlp with concurrency, timeout, and size limits.
type Downloader struct {
	cfg       config.DownloaderConfig
	semaphore chan struct{}
}

// New creates a Downloader bounded by the configured concurrency limit.
func New(cfg config.DownloaderConfig) *Downloader {
	maxConcurrent := cfg.MaxConcurrent
	if maxConcurrent <= 0 {
		maxConcurrent = 2
	}
	return &Downloader{
		cfg:       cfg,
		semaphore: make(chan struct{}, maxConcurrent),
	}
}

// ExtractURL returns the first http(s) URL found in text, or an empty string.
func ExtractURL(text string) string {
	match := urlPattern.FindString(text)
	return strings.TrimRight(match, ".,;:!?)")
}

// ValidateURL ensures the URL is a public http(s) address to prevent SSRF.
func ValidateURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q (must be http or https)", parsed.Scheme)
	}

	host := parsed.Hostname()
	if host == "" {
		return errors.New("URL is missing a hostname")
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return errors.New("local hostnames are not allowed")
	}
	if ip := net.ParseIP(host); ip != nil && isPrivateIP(ip) {
		return errors.New("private or loopback IP addresses are not allowed")
	}
	return nil
}

// Download fetches a video from rawURL using yt-dlp in an isolated temp folder.
func (d *Downloader) Download(ctx context.Context, rawURL string) (Result, error) {
	return d.download(ctx, rawURL, MediaVideo)
}

// DownloadAudio extracts an MP3 audio track from rawURL using yt-dlp + ffmpeg.
func (d *Downloader) DownloadAudio(ctx context.Context, rawURL string) (Result, error) {
	return d.download(ctx, rawURL, MediaAudio)
}

func (d *Downloader) download(ctx context.Context, rawURL string, mediaType MediaType) (Result, error) {
	if err := ValidateURL(rawURL); err != nil {
		return Result{}, err
	}

	if err := d.acquireSlot(ctx); err != nil {
		return Result{}, err
	}
	defer d.releaseSlot()

	dlCtx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()

	tempDir, err := os.MkdirTemp("", "lucia-dl-*")
	if err != nil {
		return Result{}, fmt.Errorf("create temp download directory: %w", err)
	}

	if err := d.runYtDlp(dlCtx, tempDir, rawURL, mediaType); err != nil {
		_ = os.RemoveAll(tempDir)
		return Result{}, err
	}

	filePath, sizeBytes, err := findDownloadedFile(tempDir)
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return Result{}, err
	}

	if sizeBytes > d.cfg.MaxVideoSizeBytes {
		_ = os.RemoveAll(tempDir)
		maxMB := d.cfg.MaxVideoSizeBytes / (1024 * 1024)
		return Result{}, fmt.Errorf("file exceeds the %dMB size limit", maxMB)
	}

	return Result{
		FilePath:       filePath,
		FileName:       filepath.Base(filePath),
		SizeBytes:      sizeBytes,
		MediaType:      mediaType,
		SendAsDocument: sizeBytes > d.cfg.MaxInlineSizeBytes,
		tempDir:        tempDir,
	}, nil
}

func (d *Downloader) runYtDlp(ctx context.Context, outputDir, rawURL string, mediaType MediaType) error {
	outputTemplate := filepath.Join(outputDir, "%(title).60s.%(ext)s")
	args := []string{
		"--no-playlist",
		"--no-warnings",
		"--restrict-filenames",
		"--max-filesize", fmt.Sprintf("%d", d.cfg.MaxVideoSizeBytes),
		"-o", outputTemplate,
	}

	if mediaType == MediaAudio {
		args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "0")
	} else {
		// Prefer H.264 + AAC MP4 so WhatsApp's inline player renders video reliably.
		args = append(args, "-S", "vcodec:h264,acodec:aac,ext:mp4", "--merge-output-format", "mp4")
	}

	if d.cfg.CookiesPath != "" {
		args = append(args, "--cookies", d.cfg.CookiesPath)
	}

	// "--" stops option parsing so a crafted URL cannot inject yt-dlp flags.
	args = append(args, "--", rawURL)

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return fmt.Errorf("yt-dlp failed: %s", truncateError(detail, 240))
		}
		return fmt.Errorf("yt-dlp failed: %w", err)
	}
	return nil
}

func (d *Downloader) acquireSlot(ctx context.Context) error {
	select {
	case d.semaphore <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Downloader) releaseSlot() {
	<-d.semaphore
}

func findDownloadedFile(dir string) (string, int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", 0, fmt.Errorf("read download directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		return filepath.Join(dir, entry.Name()), info.Size(), nil
	}
	return "", 0, errors.New("yt-dlp finished without producing a video file (it may exceed the size limit)")
}

func isPrivateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func truncateError(msg string, maxLen int) string {
	lines := strings.Split(msg, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) <= maxLen {
		return last
	}
	return last[:maxLen] + "..."
}
