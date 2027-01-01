// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

// FileConfig represents the persistent TOML configuration loaded from config.toml.
type FileConfig struct {
	Hearthstone HearthstoneConfig `toml:"hearthstone"`
	AI          AIConfig          `toml:"ai"`
}

// HearthstoneConfig holds Hearthstone-related settings from config.toml.
type HearthstoneConfig struct {
	LogPath string `toml:"log_path"`
}

// AIConfig holds LM Studio / OpenAI-compatible AI settings from config.toml.
type AIConfig struct {
	OpenAIAPIURL   string `toml:"openai_api_url"`
	EmbeddingModel string `toml:"embedding_model"`
}

// LoadFileConfig reads and parses a TOML configuration file at path.
// When explicit is true, a missing or empty path fails immediately.
// When explicit is false, a missing file (os.ErrNotExist) returns an empty FileConfig without error.
func LoadFileConfig(path string, explicit bool) (FileConfig, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		if explicit {
			return FileConfig{}, fmt.Errorf("config file path cannot be empty")
		}
		return FileConfig{}, nil
	}

	data, err := os.ReadFile(trimmedPath)
	if err != nil {
		if !explicit && errors.Is(err, os.ErrNotExist) {
			return FileConfig{}, nil
		}
		return FileConfig{}, fmt.Errorf("read config file %q: %w", trimmedPath, err)
	}

	var cfg FileConfig
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return FileConfig{}, fmt.Errorf("parse config file %q: %w", trimmedPath, err)
	}

	cfg.Hearthstone.LogPath = strings.TrimSpace(cfg.Hearthstone.LogPath)
	cfg.AI.OpenAIAPIURL = strings.TrimSpace(cfg.AI.OpenAIAPIURL)
	cfg.AI.EmbeddingModel = strings.TrimSpace(cfg.AI.EmbeddingModel)

	return cfg, nil
}

// DefaultConfigTemplate returns a commented-out default config.toml template
// reflecting the provided built-in defaults as reference values.
func DefaultConfigTemplate(defaultLogDir, defaultBaseURL, defaultModel string) string {
	return fmt.Sprintf(`# hscli configuration file
# Default location: ~/.config/hscli/config.toml (Windows: %%USERPROFILE%%\.config\hscli\config.toml)
# Precedence: CLI flags > config.toml > built-in defaults

[hearthstone]
# log_path = %q

[ai]
# openai_api_url = %q
# embedding_model = %q
`, defaultLogDir, defaultBaseURL, defaultModel)
}
