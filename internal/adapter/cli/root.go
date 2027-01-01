// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package cli implements Cobra commands and Bubble Tea integration for hscli.
package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

// Dependencies bundles use cases and runtime defaults required by the CLI.
type Dependencies struct {
	VersionUC       *usecase.VersionUseCase
	MonitorUC       *usecase.MonitorUseCase
	UpdateCardsUC   *usecase.UpdateCardsUseCase
	SelfUpdateUC    *usecase.SelfUpdateUseCase
	BackfillUC      *usecase.BackfillUseCase
	PurgeDataUC     *usecase.PurgeDataUseCase
	EmbedClient     *lmstudio.Client
	CurrentVer      string
	DefaultLogDir   string
	CompatiblePatch string
}

// NewRootCmd builds the hscli Cobra root command and all subcommands.
func NewRootCmd(deps Dependencies) *cobra.Command {
	var configPath string
	var openAIAPIURL string
	var embeddingModel string
	var loadedCfg config.FileConfig

	rootCmd := &cobra.Command{
		Use:   "hscli",
		Short: "Hearthstone coaching and log monitoring CLI",
		Long: "hscli monitors Hearthstone logs and deck state in real time across all formats, " +
			"persisting match telemetry to SQLite (games.db) and graph/vector embeddings to LadyBugDB (graph.db).",
		SilenceUsage: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() == "config" {
				return nil
			}

			explicit := cmd.Flags().Changed("config")
			targetPath := configPath
			if !explicit {
				targetPath = config.DefaultConfigPath()
			}

			cfg, err := config.LoadFileConfig(targetPath, explicit)
			if err != nil {
				return err
			}
			loadedCfg = cfg

			resolvedURL := lmstudio.DefaultBaseURL
			if cfg.AI.OpenAIAPIURL != "" {
				resolvedURL = cfg.AI.OpenAIAPIURL
			}
			if cmd.Flags().Changed("openai-api-url") {
				resolvedURL = openAIAPIURL
			}

			resolvedModel := lmstudio.DefaultModel
			if cfg.AI.EmbeddingModel != "" {
				resolvedModel = cfg.AI.EmbeddingModel
			}
			if cmd.Flags().Changed("embedding-model") {
				resolvedModel = embeddingModel
			}

			if deps.EmbedClient != nil {
				deps.EmbedClient.SetBaseURL(resolvedURL)
				deps.EmbedClient.SetModel(resolvedModel)
			}
			return nil
		},
	}

	rootCmd.PersistentFlags().StringVar(
		&configPath,
		"config",
		"",
		"Path to TOML configuration file (default: ~/.config/hscli/config.toml)",
	)
	rootCmd.PersistentFlags().StringVar(
		&openAIAPIURL,
		"openai-api-url",
		lmstudio.DefaultBaseURL,
		"OpenAI-compatible LM Studio API base URL for embeddings",
	)
	rootCmd.PersistentFlags().StringVar(
		&embeddingModel,
		"embedding-model",
		lmstudio.DefaultModel,
		"Embedding model name for LM Studio embeddings",
	)

	rootCmd.AddCommand(
		newVersionCmd(deps),
		newConfigCmd(deps),
		newMonitorCmd(deps, func() config.FileConfig { return loadedCfg }),
		newUpdateCmd(deps),
		newSelfUpdateCmd(deps),
		newPurgeDataCmd(deps),
	)

	return rootCmd
}

// runEmbeddingModelCheck performs a non-blocking startup check for the configured embedding model.
func runEmbeddingModelCheck(ctx context.Context, errOut io.Writer, deps Dependencies) {
	if deps.EmbedClient == nil {
		return
	}
	if err := deps.EmbedClient.CheckModelAvailability(ctx); err != nil {
		_, _ = fmt.Fprintf(
			errOut,
			"Warning: LM Studio embedding model %q is unavailable at %s (%v). Vector embedding backfill may be skipped; load the model or pass --embedding-model / --openai-api-url to override.\n",
			deps.EmbedClient.Model(),
			deps.EmbedClient.BaseURL(),
			err,
		)
	}
}

// runStartupChecks performs non-blocking card DB freshness and release update checks.
func runStartupChecks(ctx context.Context, errOut io.Writer, deps Dependencies) {
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if deps.UpdateCardsUC != nil {
		fresh, _, err := deps.UpdateCardsUC.CheckFreshness(checkCtx, usecase.DefaultCardMaxAge)
		if err == nil && !fresh {
			_, _ = fmt.Fprintln(errOut, "Hint: Local card database is missing or stale. Run 'hscli update cards' to sync.")
		}
	}

	if deps.SelfUpdateUC != nil && deps.CurrentVer != "" && deps.CurrentVer != "dev" {
		rel, hasUpdate, err := deps.SelfUpdateUC.CheckForUpdate(checkCtx, deps.CurrentVer)
		if err == nil && hasUpdate {
			_, _ = fmt.Fprintf(errOut, "Hint: A newer version (%s) is available. Run 'hscli self-update' to upgrade.\n", rel.TagName)
		}
	}
}
