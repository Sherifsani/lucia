package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultDataDir            = "./data"
	defaultAIProvider         = "claude"
	defaultClaudeModel        = "claude-haiku-5-5"
	defaultTimezone           = "UTC"
	defaultMaxVideoMB         = 50
	defaultMaxInlineVideoMB   = 16
	defaultMaxConcurrentDLs   = 2
	defaultDownloadTimeoutSec = 180
	defaultPollIntervalSec    = 15
	defaultAlarmMaxNudges     = 3
	defaultAlarmNudgeEveryMin = 2
	defaultBotName            = "Lucia"
)

// Config holds all runtime settings loaded from environment variables.
type Config struct {
	BotName        string
	DataDir        string
	AllowedGroups  map[string]bool
	AllowAllGroups bool
	Timezone       *time.Location
	TimezoneName   string

	AI         AIConfig
	Downloader DownloaderConfig
	Scheduler  SchedulerConfig
}

// AIConfig configures the active LLM provider.
type AIConfig struct {
	Provider  string
	APIKey    string
	Model     string
	BaseURL   string
	MaxTokens int
}

// DownloaderConfig controls yt-dlp execution limits and safety caps.
type DownloaderConfig struct {
	MaxVideoSizeBytes  int64
	MaxInlineSizeBytes int64
	MaxConcurrent      int
	Timeout            time.Duration
	CookiesPath        string
}

// SchedulerConfig controls reminder polling and alarm nudge behavior.
type SchedulerConfig struct {
	PollInterval    time.Duration
	AlarmMaxNudges  int
	AlarmNudgeEvery time.Duration
}

// Load reads configuration from environment variables and validates required fields.
func Load() (Config, error) {
	tzName := envOrDefault("TIMEZONE", defaultTimezone)
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return Config{}, fmt.Errorf("invalid TIMEZONE %q: %w", tzName, err)
	}

	provider := strings.ToLower(envOrDefault("AI_PROVIDER", defaultAIProvider))
	apiKey := resolveAPIKey(provider)
	if apiKey == "" {
		return Config{}, fmt.Errorf("missing API key for AI_PROVIDER=%q (set AI_API_KEY or ANTHROPIC_API_KEY)", provider)
	}

	maxVideoMB := envInt("MAX_VIDEO_MB", defaultMaxVideoMB)
	maxInlineMB := envInt("MAX_INLINE_VIDEO_MB", defaultMaxInlineVideoMB)
	allowedGroups := parseCSVSet(os.Getenv("ALLOWED_GROUPS"))

	return Config{
		BotName:        envOrDefault("BOT_NAME", defaultBotName),
		DataDir:        envOrDefault("DATA_DIR", defaultDataDir),
		AllowedGroups:  allowedGroups,
		AllowAllGroups: len(allowedGroups) == 0,
		Timezone:       loc,
		TimezoneName:   tzName,
		AI: AIConfig{
			Provider:  provider,
			APIKey:    apiKey,
			Model:     envOrDefault("AI_MODEL", defaultModelFor(provider)),
			BaseURL:   os.Getenv("AI_BASE_URL"),
			MaxTokens: envInt("AI_MAX_TOKENS", 512),
		},
		Downloader: DownloaderConfig{
			MaxVideoSizeBytes:  int64(maxVideoMB) * 1024 * 1024,
			MaxInlineSizeBytes: int64(maxInlineMB) * 1024 * 1024,
			MaxConcurrent:      envInt("MAX_CONCURRENT_DOWNLOADS", defaultMaxConcurrentDLs),
			Timeout:            time.Duration(envInt("DOWNLOAD_TIMEOUT_SECONDS", defaultDownloadTimeoutSec)) * time.Second,
			CookiesPath:        os.Getenv("YTDLP_COOKIES_PATH"),
		},
		Scheduler: SchedulerConfig{
			PollInterval:    time.Duration(envInt("SCHEDULER_POLL_SECONDS", defaultPollIntervalSec)) * time.Second,
			AlarmMaxNudges:  envInt("ALARM_MAX_NUDGES", defaultAlarmMaxNudges),
			AlarmNudgeEvery: time.Duration(envInt("ALARM_NUDGE_INTERVAL_MINUTES", defaultAlarmNudgeEveryMin)) * time.Minute,
		},
	}, nil
}

func resolveAPIKey(provider string) string {
	if key := strings.TrimSpace(os.Getenv("AI_API_KEY")); key != "" {
		return key
	}
	switch provider {
	case "claude", "anthropic":
		return strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY"))
	case "openai":
		return strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	case "gemini":
		return strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	default:
		return ""
	}
}

func defaultModelFor(provider string) string {
	switch provider {
	case "claude", "anthropic":
		return defaultClaudeModel
	default:
		return ""
	}
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func parseCSVSet(raw string) map[string]bool {
	result := make(map[string]bool)
	for _, item := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			result[trimmed] = true
		}
	}
	return result
}
