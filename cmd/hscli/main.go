// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package main is the composition root for the hscli binary.
package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/cli"
	"github.com/gpfister/hs-coach-cli/internal/adapter/github"
	"github.com/gpfister/hs-coach-cli/internal/adapter/hearthstonejson"
	"github.com/gpfister/hs-coach-cli/internal/adapter/logwatcher"
	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/ladybug"
	"github.com/gpfister/hs-coach-cli/internal/infrastructure/buildinfo"
	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	repo, err := ladybug.Open(config.DefaultDBPath())
	if err != nil {
		return fmt.Errorf("open local ladybugdb: %w", err)
	}
	defer func() { _ = repo.Close() }()

	cardClient := hearthstonejson.NewClient("", nil)
	releaseClient := github.NewReleaseClient("", "", nil)
	binaryUpdater := github.NewSelfUpdater(runtime.GOOS, os.Executable)
	watcher := logwatcher.NewWatcher(500 * time.Millisecond)

	deps := cli.Dependencies{
		VersionUC:     usecase.NewVersionUseCase(buildinfo.Version, buildinfo.Commit, buildinfo.Copyright, os.Executable),
		MonitorUC:     usecase.NewMonitorUseCase(watcher, repo),
		UpdateCardsUC: usecase.NewUpdateCardsUseCase(cardClient, repo, nil),
		SelfUpdateUC:  usecase.NewSelfUpdateUseCase(releaseClient, binaryUpdater),
		CurrentVer:    buildinfo.Version,
		DefaultLogDir: config.DefaultHearthstoneLogDir(),
	}

	rootCmd := cli.NewRootCmd(deps)
	return rootCmd.Execute()
}
