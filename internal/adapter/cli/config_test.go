// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/cli"
	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
)

func TestConfigCmd_OutputsTemplateOffline(t *testing.T) {
	var modelsHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			modelsHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	embedClient := lmstudio.NewClient(srv.URL, "", srv.Client())
	cmd := cli.NewRootCmd(cli.Dependencies{
		EmbedClient:   embedClient,
		DefaultLogDir: "/Applications/Hearthstone/Logs",
	})

	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"config"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(config) error: %v", err)
	}
	if modelsHits.Load() != 0 {
		t.Fatalf("expected 0 /models requests, got %d", modelsHits.Load())
	}

	got := out.String()
	for _, want := range []string{
		"[hearthstone]",
		`# log_path = "/Applications/Hearthstone/Logs"`,
		"[ai]",
		"# openai_api_url =",
		"# embedding_model =",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("config output missing %q:\n%s", want, got)
		}
	}
}

func TestConfigCmd_SucceedsWithMalformedDefaultConfig(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	cfgDir := filepath.Join(tmpHome, ".config", "hscli")
	if err := os.MkdirAll(cfgDir, 0o750); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[broken\n"), 0o600); err != nil {
		t.Fatalf("write malformed default config: %v", err)
	}

	cmd := cli.NewRootCmd(cli.Dependencies{})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"config"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("expected hscli config to succeed even with malformed default config, got: %v", err)
	}
	if !strings.Contains(out.String(), "[hearthstone]") {
		t.Fatalf("expected template output, got:\n%s", out.String())
	}
}
