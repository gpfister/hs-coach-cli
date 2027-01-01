// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/gpfister/hs-coach-cli/internal/adapter/cli/tui"
	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

func newMonitorCmd(deps Dependencies, getCfg func() config.FileConfig) *cobra.Command {
	var (
		localDB            bool
		verbose            bool
		hearthstoneLogPath string
		legacyLogDir       string
		packCode           string
	)

	cmd := &cobra.Command{
		Use:   "monitor",
		Short: "Monitor Hearthstone logs in real time across all formats",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.MonitorUC == nil {
				return fmt.Errorf("monitor use case is not configured")
			}

			runStartupChecks(cmd.Context(), cmd.ErrOrStderr(), deps)
			runEmbeddingModelCheck(cmd.Context(), cmd.ErrOrStderr(), deps)

			logDir := deps.DefaultLogDir
			if getCfg != nil {
				if cfg := getCfg(); cfg.Hearthstone.LogPath != "" {
					logDir = cfg.Hearthstone.LogPath
				}
			}
			if cmd.Flags().Changed("hearthstone-log-path") || hearthstoneLogPath != "" {
				logDir = hearthstoneLogPath
			} else if cmd.Flags().Changed("log-dir") || legacyLogDir != "" {
				logDir = legacyLogDir
			}
			if packCode == "" {
				packCode = domain.DefaultLatestPackCode
			}

			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()

			eventsCh := make(chan domain.GameEvent, 32)
			model := tui.NewMonitorModel(localDB, verbose, packCode, cancel)

			// Non-fullscreen Bubble Tea program: tea.WithAltScreen() is intentionally omitted.
			program := tea.NewProgram(
				model,
				tea.WithInput(cmd.InOrStdin()),
				tea.WithOutput(cmd.OutOrStdout()),
			)

			go func() {
				err := deps.MonitorUC.Run(ctx, usecase.MonitorConfig{
					LogDir:          logDir,
					LocalDB:         localDB,
					Verbose:         verbose,
					LatestPackCode:  packCode,
					CompatiblePatch: deps.CompatiblePatch,
				}, eventsCh)
				program.Send(tui.DoneMsg{Err: err})
			}()

			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case ev, ok := <-eventsCh:
						if !ok {
							return
						}
						program.Send(tui.EventMsg(ev))
					}
				}
			}()

			if _, err := program.Run(); err != nil && ctx.Err() == nil {
				return fmt.Errorf("run terminal UI: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&localDB, "local-db", false, "Persist game telemetry and replays to dual-engine local storage (games.db + graph.db)")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "Enable verbose event output")
	cmd.Flags().StringVar(&hearthstoneLogPath, "hearthstone-log-path", "", "Path to Hearthstone Logs directory (<path/to/root/log/folder>)")
	cmd.Flags().StringVar(&legacyLogDir, "log-dir", "", "Override Hearthstone Logs directory")
	_ = cmd.Flags().MarkHidden("log-dir")
	_ = cmd.Flags().MarkDeprecated("log-dir", "use --hearthstone-log-path instead")
	cmd.Flags().StringVar(&packCode, "pack", domain.DefaultLatestPackCode, "Target Hearthstone pack code")

	return cmd
}
