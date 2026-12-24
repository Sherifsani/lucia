package ai

import (
	"fmt"
	"strings"

	"lucia/internal/config"
)

// NewProvider builds the configured AI provider.
// To support another vendor (e.g. OpenAI or Gemini), implement Provider in a
// new file (e.g. openai.go) and add a case below.
func NewProvider(cfg config.AIConfig) (Provider, error) {
	switch strings.ToLower(cfg.Provider) {
	case "claude", "anthropic":
		return NewClaudeProvider(ClaudeOptions{
			APIKey:    cfg.APIKey,
			Model:     cfg.Model,
			BaseURL:   cfg.BaseURL,
			MaxTokens: cfg.MaxTokens,
		})
	default:
		return nil, fmt.Errorf("unsupported AI provider %q (currently supported: claude)", cfg.Provider)
	}
}
