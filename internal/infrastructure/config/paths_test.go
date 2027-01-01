// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
)

func TestDataDirForOS(t *testing.T) {
	darwinDir := config.DataDirForOS("darwin", func(key string) string {
		if key == "HOME" {
			return "/Users/testuser"
		}
		return ""
	})
	wantDarwin := filepath.Join("/Users/testuser", ".hscli")
	if darwinDir != wantDarwin {
		t.Fatalf("darwin DataDirForOS = %q, want %q", darwinDir, wantDarwin)
	}

	winDir := config.DataDirForOS("windows", func(key string) string {
		if key == "USERPROFILE" {
			return `C:\Users\testuser`
		}
		return ""
	})
	wantWin := filepath.Join(`C:\Users\testuser`, ".hscli")
	if winDir != wantWin {
		t.Fatalf("windows DataDirForOS = %q, want %q", winDir, wantWin)
	}
}

func TestDefaultDBPaths(t *testing.T) {
	gamesPath := config.DefaultGamesDBPath()
	if !strings.HasSuffix(gamesPath, filepath.Join(".hscli", "games.db")) {
		t.Fatalf("unexpected DefaultGamesDBPath: %q", gamesPath)
	}
	graphPath := config.DefaultGraphDBPath()
	if !strings.HasSuffix(graphPath, filepath.Join(".hscli", "graph.db")) {
		t.Fatalf("unexpected DefaultGraphDBPath: %q", graphPath)
	}
}

func TestIsPatchCompatible(t *testing.T) {
	if !config.IsPatchCompatible("") {
		t.Error("expected empty patch to be compatible")
	}
	if !config.IsPatchCompatible(config.CompatibleHearthstonePatch) {
		t.Error("expected exact compatible patch to match")
	}
	if !config.IsPatchCompatible(config.CompatibleHearthstonePatch + ".1") {
		t.Error("expected minor-matching patch to be compatible")
	}
	if config.IsPatchCompatible("99.0") {
		t.Error("expected mismatched patch 99.0 to be incompatible")
	}
}

func TestConfigPathForOS(t *testing.T) {
	darwinPath := config.ConfigPathForOS("darwin", func(key string) string {
		if key == "HOME" {
			return "/Users/testuser"
		}
		return ""
	})
	wantDarwin := filepath.Join("/Users/testuser", ".config", "hscli", "config.toml")
	if darwinPath != wantDarwin {
		t.Fatalf("darwin ConfigPathForOS = %q, want %q", darwinPath, wantDarwin)
	}

	linuxPath := config.ConfigPathForOS("linux", func(key string) string {
		if key == "HOME" {
			return "/home/testuser"
		}
		return ""
	})
	wantLinux := filepath.Join("/home/testuser", ".config", "hscli", "config.toml")
	if linuxPath != wantLinux {
		t.Fatalf("linux ConfigPathForOS = %q, want %q", linuxPath, wantLinux)
	}

	winPath := config.ConfigPathForOS("windows", func(key string) string {
		if key == "USERPROFILE" {
			return `C:\Users\testuser`
		}
		return ""
	})
	wantWin := filepath.Join(`C:\Users\testuser`, ".config", "hscli", "config.toml")
	if winPath != wantWin {
		t.Fatalf("windows ConfigPathForOS = %q, want %q", winPath, wantWin)
	}
}
