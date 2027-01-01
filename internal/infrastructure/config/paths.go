// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package config resolves OS-specific directories for Hearthstone logs and local dual-engine storage.
package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CompatibleHearthstonePatch is the hardcoded Hearthstone release-notes patch targeted by this hscli build.
const CompatibleHearthstonePatch = "31.4"

// DefaultDataDir returns the base directory for hscli local data (SQLite and LadyBugDB).
func DefaultDataDir() string {
	return DataDirForOS(runtime.GOOS, os.Getenv)
}

// DataDirForOS computes the hscli data directory for a specific OS and environment lookup.
func DataDirForOS(goos string, getenv func(string) string) string {
	if goos == "windows" {
		if userProfile := getenv("USERPROFILE"); userProfile != "" {
			return filepath.Join(userProfile, ".hscli")
		}
	}
	home := getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return ".hscli"
	}
	return filepath.Join(home, ".hscli")
}

// DefaultGamesDBPath returns the default local SQLite database path (<data_dir>/games.db).
func DefaultGamesDBPath() string {
	return filepath.Join(DefaultDataDir(), "games.db")
}

// DefaultGraphDBPath returns the default local embedded LadyBugDB path (<data_dir>/graph.db).
func DefaultGraphDBPath() string {
	return filepath.Join(DefaultDataDir(), "graph.db")
}

// DefaultDBPath returns the default local embedded LadyBugDB path.
func DefaultDBPath() string {
	return DefaultGraphDBPath()
}

// DefaultConfigPath returns the default TOML configuration file path for the current OS.
func DefaultConfigPath() string {
	return ConfigPathForOS(runtime.GOOS, os.Getenv)
}

// ConfigPathForOS computes the hscli TOML configuration file path for a specific OS and environment lookup.
//
//nolint:revive // Explicit API name matching DefaultConfigPath.
func ConfigPathForOS(goos string, getenv func(string) string) string {
	if goos == "windows" {
		if userProfile := getenv("USERPROFILE"); userProfile != "" {
			return filepath.Join(userProfile, ".config", "hscli", "config.toml")
		}
	}
	home := getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return filepath.Join(".config", "hscli", "config.toml")
	}
	return filepath.Join(home, ".config", "hscli", "config.toml")
}

// IsPatchCompatible reports whether a detected Hearthstone patch matches CompatibleHearthstonePatch.
// An empty detected patch is treated as compatible (unknown) to avoid false-positive warnings.
func IsPatchCompatible(detected string) bool {
	trimmed := strings.TrimSpace(detected)
	if trimmed == "" {
		return true
	}
	if trimmed == CompatibleHearthstonePatch {
		return true
	}
	return strings.HasPrefix(trimmed, CompatibleHearthstonePatch+".")
}

// DefaultHearthstoneLogDir returns the default Hearthstone Logs directory for the current OS.
func DefaultHearthstoneLogDir() string {
	return HearthstoneLogDirForOS(runtime.GOOS, os.Getenv)
}

// HearthstoneLogDirForOS returns the Hearthstone Logs directory for a specific OS.
func HearthstoneLogDirForOS(goos string, getenv func(string) string) string {
	switch goos {
	case "darwin":
		return "/Applications/Hearthstone/Logs"
	case "windows":
		progFiles := getenv("ProgramFiles(x86)")
		if progFiles == "" {
			progFiles = `C:\Program Files (x86)`
		}
		return filepath.Join(progFiles, "Hearthstone", "Logs")
	default:
		home := getenv("HOME")
		if home == "" {
			return filepath.Join("Hearthstone", "Logs")
		}
		return filepath.Join(home, "Hearthstone", "Logs")
	}
}
