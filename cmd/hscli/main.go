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
	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/adapter/logwatcher"
	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/ladybug"
	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/sqlite"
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
	sqlRepo, err := sqlite.Open(config.DefaultGamesDBPath())
	if err != nil {
		return fmt.Errorf("open local sqlite games.db: %w", err)
	}
	defer func() { _ = sqlRepo.Close() }()

	graphRepo, err := ladybug.Open(config.DefaultGraphDBPath())
	if err != nil {
		return fmt.Errorf("open local ladybugdb graph.db: %w", err)
	}
	defer func() { _ = graphRepo.Close() }()

	embedClient := lmstudio.NewClient("", "", nil)
	backfillUC := usecase.NewBackfillUseCase(sqlRepo, graphRepo, embedClient, nil)

	cardClient := hearthstonejson.NewClient("", nil)
	releaseClient := github.NewReleaseClient("", "", nil)
	binaryUpdater := github.NewSelfUpdater(runtime.GOOS, os.Executable)
	sigVerifier := github.NewOSSignatureVerifier(runtime.GOOS)
	watcher := logwatcher.NewWatcher(500 * time.Millisecond)

	deps := cli.Dependencies{
		VersionUC:       usecase.NewVersionUseCase(buildinfo.Version, buildinfo.Commit, buildinfo.Copyright, os.Executable),
		MonitorUC:       usecase.NewMonitorUseCase(watcher, sqlRepo, usecase.WithGameStore(sqlRepo), usecase.WithBackfill(backfillUC)),
		UpdateCardsUC:   usecase.NewUpdateCardsUseCase(cardClient, sqlRepo, nil, usecase.WithCardBackfill(backfillUC)),
		SelfUpdateUC:    usecase.NewSelfUpdateUseCase(releaseClient, binaryUpdater, sigVerifier),
		BackfillUC:      backfillUC,
		EmbedClient:     embedClient,
		CurrentVer:      buildinfo.Version,
		DefaultLogDir:   config.DefaultHearthstoneLogDir(),
		CompatiblePatch: config.CompatibleHearthstonePatch,
	}

	rootCmd := cli.NewRootCmd(deps)
	return rootCmd.Execute()
}
