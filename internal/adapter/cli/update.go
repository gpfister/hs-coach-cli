// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newUpdateCmd(deps Dependencies) *cobra.Command {
	updateCmd := &cobra.Command{
		Use:   "update",
		Short: "Update local hscli resources",
	}

	cardsCmd := &cobra.Command{
		Use:   "cards",
		Short: "Synchronize Hearthstone card metadata from api.hearthstonejson.com",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.UpdateCardsUC == nil {
				return fmt.Errorf("update cards use case is not configured")
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "Syncing Hearthstone card metadata from api.hearthstonejson.com...")
			count, err := deps.UpdateCardsUC.Sync(cmd.Context())
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "Successfully synchronized %d collectible cards into local LadyBugDB.\n", count)
			return nil
		},
	}

	updateCmd.AddCommand(cardsCmd)
	return updateCmd
}
