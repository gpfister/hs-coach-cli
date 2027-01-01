// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package config resolves OS-specific directories for Hearthstone logs and local LadyBugDB storage.
package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// DefaultDataDir returns the base directory for hscli local data (LadyBugDB and cache).
func DefaultDataDir() string {
	return DataDirForOS(runtime.GOOS, os.Getenv)
}

// DataDirForOS computes the hscli data directory for a specific OS and environment lookup.
func DataDirForOS(goos string, getenv func(string) string) string {
	if goos == "windows" {
		if localAppData := getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "hs-coach-cli")
		}
	}
	home := getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return ".hs-coach-cli"
	}
	return filepath.Join(home, ".hs-coach-cli")
}

// DefaultDBPath returns the default local embedded LadyBugDB path.
func DefaultDBPath() string {
	return filepath.Join(DefaultDataDir(), "hscli.lbdb")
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
