// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/infrastructure/config"
)

func newConfigCmd(deps Dependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Print a commented-out default config.toml template",
		RunE: func(cmd *cobra.Command, _ []string) error {
			defaultLogDir := deps.DefaultLogDir
			if defaultLogDir == "" {
				defaultLogDir = config.DefaultHearthstoneLogDir()
			}
			tmpl := config.DefaultConfigTemplate(
				defaultLogDir,
				lmstudio.DefaultBaseURL,
				lmstudio.DefaultModel,
			)
			_, err := fmt.Fprint(cmd.OutOrStdout(), tmpl)
			return err
		},
	}
}
