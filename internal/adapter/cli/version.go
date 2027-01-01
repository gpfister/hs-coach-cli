// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCmd(deps Dependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Display version, Git commit SHA, binary SHA-256, and copyright",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.VersionUC == nil {
				return fmt.Errorf("version use case is not configured")
			}
			info, err := deps.VersionUC.Execute(cmd.Context())
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "hscli version %s\n", info.Version)
			_, _ = fmt.Fprintf(out, "commit: %s\n", info.Commit)
			_, _ = fmt.Fprintf(out, "sha256: %s\n", info.BinarySHA256)
			_, _ = fmt.Fprintf(out, "%s\n", info.Copyright)
			return nil
		},
	}
}
