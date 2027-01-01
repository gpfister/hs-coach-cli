// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

func newPurgeDataCmd(deps Dependencies) *cobra.Command {
	var yes bool
	var force bool

	cmd := &cobra.Command{
		Use:   "purge-data",
		Short: "Delete local games.db and graph.db databases",
		Long: "Delete local SQLite (games.db, -wal, -shm) and LadyBugDB (graph.db) data " +
			"so databases can be cleanly re-initialized without running startup or network checks.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.PurgeDataUC == nil {
				return fmt.Errorf("purge-data use case is not configured")
			}

			out := cmd.OutOrStdout()
			if !yes && !force {
				_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Are you sure you want to delete local games.db and graph.db data? [y/N]: ")
				reader := bufio.NewReader(cmd.InOrStdin())
				line, err := reader.ReadString('\n')
				if err != nil && !errors.Is(err, io.EOF) {
					return fmt.Errorf("read confirmation: %w", err)
				}
				answer := strings.ToLower(strings.TrimSpace(line))
				if answer != "y" && answer != "yes" {
					_, _ = fmt.Fprintln(out, "Aborted.")
					return nil
				}
			}

			res, err := deps.PurgeDataUC.Execute(cmd.Context())
			if err != nil {
				return err
			}

			if len(res.RemovedPaths) == 0 {
				_, _ = fmt.Fprintln(out, "No local data found to purge.")
				return nil
			}

			_, _ = fmt.Fprintln(out, "Removed local data:")
			for _, p := range res.RemovedPaths {
				_, _ = fmt.Fprintf(out, "  - %s\n", p)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip interactive confirmation prompt")
	cmd.Flags().BoolVar(&force, "force", false, "Alias for --yes; skip interactive confirmation prompt")

	return cmd
}
