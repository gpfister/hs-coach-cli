// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

func setupPurgeTestFiles(t *testing.T) (gamesDB, graphDB string) {
	t.Helper()
	tmpDir := t.TempDir()
	gamesDB = filepath.Join(tmpDir, "games.db")
	graphDB = filepath.Join(tmpDir, "graph.db")

	if err := os.WriteFile(gamesDB, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write games.db: %v", err)
	}
	if err := os.WriteFile(gamesDB+"-wal", []byte("wal"), 0o600); err != nil {
		t.Fatalf("write games.db-wal: %v", err)
	}
	if err := os.WriteFile(gamesDB+"-shm", []byte("shm"), 0o600); err != nil {
		t.Fatalf("write games.db-shm: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(graphDB, "sub"), 0o750); err != nil {
		t.Fatalf("mkdir graph.db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(graphDB, "sub", "node"), []byte("data"), 0o600); err != nil {
		t.Fatalf("write graph.db data: %v", err)
	}

	return gamesDB, graphDB
}

func TestPurgeDataCmd_InteractiveAbort(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{name: "explicit no", input: "n\n"},
		{name: "empty input", input: "\n"},
		{name: "eof", input: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gamesDB, graphDB := setupPurgeTestFiles(t)
			cmd := NewRootCmd(Dependencies{
				PurgeDataUC: usecase.NewPurgeDataUseCase(gamesDB, graphDB),
			})

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetIn(strings.NewReader(tc.input))
			cmd.SetArgs([]string{"purge-data"})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}
			if !strings.Contains(stderr.String(), "[y/N]") {
				t.Errorf("expected prompt on stderr, got %q", stderr.String())
			}
			if !strings.Contains(stdout.String(), "Aborted.") {
				t.Errorf("expected Aborted. on stdout, got %q", stdout.String())
			}

			if _, err := os.Stat(gamesDB); err != nil {
				t.Errorf("expected %s to remain untouched: %v", gamesDB, err)
			}
			if _, err := os.Stat(graphDB); err != nil {
				t.Errorf("expected %s to remain untouched: %v", graphDB, err)
			}
		})
	}
}

func TestPurgeDataCmd_InteractiveConfirm(t *testing.T) {
	for _, input := range []string{"y\n", "YES\n"} {
		t.Run(strings.TrimSpace(input), func(t *testing.T) {
			gamesDB, graphDB := setupPurgeTestFiles(t)
			cmd := NewRootCmd(Dependencies{
				PurgeDataUC: usecase.NewPurgeDataUseCase(gamesDB, graphDB),
			})

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetIn(strings.NewReader(input))
			cmd.SetArgs([]string{"purge-data"})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}
			outStr := stdout.String()
			if !strings.Contains(outStr, "Removed local data:") {
				t.Errorf("expected Removed local data: in stdout, got %q", outStr)
			}
			if !strings.Contains(outStr, gamesDB) || !strings.Contains(outStr, graphDB) {
				t.Errorf("expected removed paths in stdout, got %q", outStr)
			}

			for _, p := range []string{gamesDB, gamesDB + "-wal", gamesDB + "-shm", graphDB} {
				if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected %s to be deleted, stat err = %v", p, err)
				}
			}
		})
	}
}

func TestPurgeDataCmd_FlagsBypassPromptAndIdempotent(t *testing.T) {
	for _, flag := range []string{"--yes", "-y", "--force"} {
		t.Run(flag, func(t *testing.T) {
			gamesDB, graphDB := setupPurgeTestFiles(t)
			cmd := NewRootCmd(Dependencies{
				PurgeDataUC: usecase.NewPurgeDataUseCase(gamesDB, graphDB),
			})

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs([]string{"purge-data", flag})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
			if !strings.Contains(stdout.String(), "Removed local data:") {
				t.Errorf("expected Removed local data:, got %q", stdout.String())
			}

			stdout.Reset()
			cmd2 := NewRootCmd(Dependencies{
				PurgeDataUC: usecase.NewPurgeDataUseCase(gamesDB, graphDB),
			})
			cmd2.SetOut(&stdout)
			cmd2.SetErr(&stderr)
			cmd2.SetArgs([]string{"purge-data", flag})

			if err := cmd2.Execute(); err != nil {
				t.Fatalf("Execute() second run error: %v", err)
			}
			if !strings.Contains(stdout.String(), "No local data found to purge.") {
				t.Errorf("expected No local data found to purge., got %q", stdout.String())
			}
		})
	}
}

func TestPurgeDataCmd_WithConfigOffline(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[ai]\nembedding_model = \"custom\"\n"), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	gamesDB := filepath.Join(tmpDir, "games.db")
	graphDB := filepath.Join(tmpDir, "graph.db")
	if err := os.WriteFile(gamesDB, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write games.db: %v", err)
	}

	cmd := NewRootCmd(Dependencies{
		PurgeDataUC: usecase.NewPurgeDataUseCase(gamesDB, graphDB),
	})

	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"purge-data", "--yes", "--config", cfgPath})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if !strings.Contains(stdout.String(), gamesDB) {
		t.Errorf("expected %s in stdout, got %q", gamesDB, stdout.String())
	}
	if _, err := os.Stat(gamesDB); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected %s to be deleted, stat err = %v", gamesDB, err)
	}
}
