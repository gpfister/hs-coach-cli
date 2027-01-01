// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

func newSelfUpdateCmd(deps Dependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "self-update",
		Short: "Update hscli from GitHub Releases with SHA-256 verification",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.SelfUpdateUC == nil {
				return fmt.Errorf("self-update use case is not configured")
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "Checking GitHub Releases for hs-coach-cli...")

			rel, updated, err := deps.SelfUpdateUC.Update(cmd.Context(), deps.CurrentVer, runtime.GOOS, runtime.GOARCH)
			if err != nil {
				return err
			}
			if !updated {
				if rel.TagName == "" {
					_, _ = fmt.Fprintln(out, "No published releases found.")
				} else {
					_, _ = fmt.Fprintf(out, "hscli is already up to date (%s).\n", rel.TagName)
				}
				return nil
			}

			_, _ = fmt.Fprintf(out, "Successfully updated hscli to %s (SHA-256 verified).\n", rel.TagName)
			return nil
		},
	}
}
