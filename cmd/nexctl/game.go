package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
)

func newGameCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "game",
		Short: "Manage your game collection",
	}
	cmd.AddCommand(newGameListCmd())
	cmd.AddCommand(newGameShowCmd())
	cmd.AddCommand(newGameAddCmd())
	cmd.AddCommand(newGameAcquireCmd())
	cmd.AddCommand(newGameRmCmd())
	cmd.AddCommand(newGameEditCmd())
	cmd.AddCommand(newGameCoverCmd())
	cmd.AddCommand(newGameStatsCmd())
	cmd.AddCommand(newGameFiltersCmd())
	return cmd
}

// resolveUserGameRef resolves a game ref in the user's library (chooseMatch).
func resolveUserGameRef(cmd *cobra.Command, c *cliclient.Client, key, ref string) (*cliclient.UserGame, error) {
	games, err := clientops.FindUserGamesByRef(cmd.Context(), c, key, ref)
	if err != nil {
		return nil, err
	}
	return chooseMatch(cmd, ref, games, matchText[cliclient.UserGame]{
		none:   "no game matching %q in your library",
		noun:   "games",
		rerun:  "an id",
		listed: func(u *cliclient.UserGame) string { return u.ID + "  " + u.Title() },
		picked: func(u *cliclient.UserGame) string { return u.Title() + "  [" + statusOf(u) + "]" },
		prompt: "Select a game",
	})
}

// resolveGameIDs resolves each game ref to a user-game id, in order.
func resolveGameIDs(cmd *cobra.Command, c *cliclient.Client, key string, refs []string) ([]string, error) {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		u, err := resolveUserGameRef(cmd, c, key, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, u.ID)
	}
	return ids, nil
}

// interactive reports whether rich prompts are allowed: a TTY and none of
// --json/--quiet/--yes set.
func interactive(cmd *cobra.Command) bool {
	if flagBool(cmd, "json") || flagBool(cmd, "quiet") || flagBool(cmd, "yes") {
		return false
	}
	// Probe the command's own input (honors cmd.SetIn in tests); a non-*os.File
	// reader (e.g. a piped bytes.Reader) is never a TTY.
	if f, ok := cmd.InOrStdin().(*os.File); ok {
		return term.IsTerminal(int(f.Fd()))
	}
	return false
}

func statusOf(u *cliclient.UserGame) string {
	if u.IsWishlisted {
		return "wishlist"
	}
	if u.PlayStatus == nil || *u.PlayStatus == "" {
		return "-"
	}
	return *u.PlayStatus
}

func ratingOf(u *cliclient.UserGame) string {
	if u.PersonalRating == nil {
		return "-"
	}
	return strconv.Itoa(*u.PersonalRating)
}

func platformsOf(u *cliclient.UserGame) string {
	if len(u.Platforms) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(u.Platforms))
	for _, p := range u.Platforms {
		if p.Platform != nil {
			parts = append(parts, *p.Platform)
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ",")
}

func tagsOf(u *cliclient.UserGame) string {
	if len(u.Tags) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(u.Tags))
	for _, t := range u.Tags {
		parts = append(parts, t.Name)
	}
	return strings.Join(parts, ",")
}
