package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/cliui"
)

func newGameCoverCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cover",
		Short: "Set or remove your own cover for a game",
	}
	cmd.AddCommand(newGameCoverSetCmd())
	cmd.AddCommand(newGameCoverRmCmd())
	return cmd
}

func newGameCoverSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <ref> <file>",
		Short: "Show your own image instead of IGDB's cover (JPEG, PNG or still WebP, up to 10 MB)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[1]) //nolint:gosec // the user's own image, named on the command line
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUserGameRef(cmd, c, p.Key, args[0])
			if err != nil {
				return err
			}
			updated, err := c.SetCustomCover(cmd.Context(), p.Key, u.ID, filepath.Base(args[1]), f)
			if err != nil {
				return fmt.Errorf("set cover failed: %w", err)
			}
			return printCoverChange(cmd, updated, "Set your cover for %q.\n")
		},
	}
}

func newGameCoverRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <ref>",
		Short: "Remove your own cover from a game, going back to IGDB's",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUserGameRef(cmd, c, p.Key, args[0])
			if err != nil {
				return err
			}
			updated, err := c.RemoveCustomCover(cmd.Context(), p.Key, u.ID)
			if err != nil {
				return fmt.Errorf("remove cover failed: %w", err)
			}
			return printCoverChange(cmd, updated, "Removed your cover for %q.\n")
		},
	}
}

func printCoverChange(cmd *cobra.Command, u *cliclient.UserGame, text string) error {
	out := cmd.OutOrStdout()
	switch {
	case flagBool(cmd, "json"):
		return cliui.EncodeJSON(out, u)
	case flagBool(cmd, "quiet"):
		fmt.Fprintln(out, u.ID)
	default:
		fmt.Fprintf(out, text, u.Title())
	}
	return nil
}

// coverOf is whose cover the user sees: custom, igdb or none, or "-" from a
// server too old to say.
func coverOf(u *cliclient.UserGame) string { return deref(&u.CoverSource) }
