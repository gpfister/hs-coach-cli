// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
)

func TestLoadFileConfig_MissingDefault(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nonexistent.toml")
	cfg, err := config.LoadFileConfig(missing, false)
	if err != nil {
		t.Fatalf("expected nil error for missing default config, got: %v", err)
	}
	if cfg != (config.FileConfig{}) {
		t.Fatalf("expected empty FileConfig, got: %+v", cfg)
	}
}

func TestLoadFileConfig_MissingExplicit(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nonexistent.toml")
	if _, err := config.LoadFileConfig(missing, true); err == nil {
		t.Fatal("expected error for missing explicit config, got nil")
	}
}

func TestLoadFileConfig_EmptyExplicitPath(t *testing.T) {
	if _, err := config.LoadFileConfig("   ", true); err == nil {
		t.Fatal("expected error for empty explicit config path, got nil")
	}
}

func TestLoadFileConfig_MalformedAndWrongTypes(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{
			name:    "invalid syntax",
			content: "[hearthstone\nlog_path = \"/tmp\"\n",
		},
		{
			name:    "wrong type for log_path",
			content: "[hearthstone]\nlog_path = 123\n",
		},
		{
			name:    "wrong type for openai_api_url",
			content: "[ai]\nopenai_api_url = true\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(p, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write temp config: %v", err)
			}
			for _, explicit := range []bool{false, true} {
				if _, err := config.LoadFileConfig(p, explicit); err == nil {
					t.Fatalf("expected parse error for %s (explicit=%v), got nil", tc.name, explicit)
				}
			}
		})
	}
}

func TestLoadFileConfig_WhitespaceOnlyTreatedAsUnset(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	content := `
[hearthstone]
log_path = "   "

[ai]
openai_api_url = ""
embedding_model = "	 "
`
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cfg, err := config.LoadFileConfig(p, true)
	if err != nil {
		t.Fatalf("LoadFileConfig unexpected error: %v", err)
	}
	if cfg.Hearthstone.LogPath != "" {
		t.Fatalf("expected empty LogPath, got %q", cfg.Hearthstone.LogPath)
	}
	if cfg.AI.OpenAIAPIURL != "" {
		t.Fatalf("expected empty OpenAIAPIURL, got %q", cfg.AI.OpenAIAPIURL)
	}
	if cfg.AI.EmbeddingModel != "" {
		t.Fatalf("expected empty EmbeddingModel, got %q", cfg.AI.EmbeddingModel)
	}
}

func TestLoadFileConfig_ValidValuesTrimmed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	content := `
[hearthstone]
log_path = "  /custom/Hearthstone/Logs  "

[ai]
openai_api_url = "  http://127.0.0.1:9999/v1  "
embedding_model = "  custom-embed  "
`
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cfg, err := config.LoadFileConfig(p, false)
	if err != nil {
		t.Fatalf("LoadFileConfig unexpected error: %v", err)
	}
	if cfg.Hearthstone.LogPath != "/custom/Hearthstone/Logs" {
		t.Fatalf("LogPath = %q, want %q", cfg.Hearthstone.LogPath, "/custom/Hearthstone/Logs")
	}
	if cfg.AI.OpenAIAPIURL != "http://127.0.0.1:9999/v1" {
		t.Fatalf("OpenAIAPIURL = %q, want %q", cfg.AI.OpenAIAPIURL, "http://127.0.0.1:9999/v1")
	}
	if cfg.AI.EmbeddingModel != "custom-embed" {
		t.Fatalf("EmbeddingModel = %q, want %q", cfg.AI.EmbeddingModel, "custom-embed")
	}
}

func TestDefaultConfigTemplate(t *testing.T) {
	tmpl := config.DefaultConfigTemplate("/Applications/Hearthstone/Logs", "http://localhost:1234/v1", "text-embedding-nomic-embed-text-v1.5")
	for _, want := range []string{
		"[hearthstone]",
		`# log_path = "/Applications/Hearthstone/Logs"`,
		"[ai]",
		`# openai_api_url = "http://localhost:1234/v1"`,
		`# embedding_model = "text-embedding-nomic-embed-text-v1.5"`,
	} {
		if !strings.Contains(tmpl, want) {
			t.Fatalf("template missing %q:\n%s", want, tmpl)
		}
	}
}
