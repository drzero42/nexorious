package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
	"github.com/drzero42/nexorious/internal/enum"
)

func newGameAddCmd() *cobra.Command {
	var (
		status, platform, storefront string
		notes                        string
		wishlist, loved              bool
		rating                       int
	)
	cmd := &cobra.Command{
		Use:   "add <title>",
		Short: "Add a game to your collection (IGDB lookup)",
		Long: "Add a game to your collection via IGDB lookup.\n\n" +
			"The query supports backend ID inference: \"igdb:NNNN\" does an exact\n" +
			"ID lookup, a bare \"NNNN\" does an ID lookup plus a name search, and\n" +
			"anything else is a name search.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			if wishlist && platform != "" {
				return fmt.Errorf("--wishlist and --platform are mutually exclusive")
			}
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			c := cliclient.New(p.URL)

			cand, err := resolveIGDBCandidate(cmd, c, p.Key, args[0])
			if err != nil {
				return err
			}
			if _, err := c.ImportIGDBGame(cmd.Context(), p.Key, cand.IgdbID); err != nil {
				return fmt.Errorf("import IGDB game failed: %w", err)
			}

			in := cliclient.CreateUserGameInput{
				GameID:       cand.IgdbID,
				PlayStatus:   status,
				IsLoved:      loved,
				IsWishlisted: wishlist,
			}
			if cmd.Flags().Changed("rating") {
				in.PersonalRating = &rating
			}
			if cmd.Flags().Changed("notes") {
				in.PersonalNotes = &notes
			}
			if platform != "" {
				pl, sf := clientops.SplitPlatform(platform)
				if storefront != "" {
					sf = storefront
				}
				if err := clientops.ValidatePlatform(cmd.Context(), c, p.Key, pl); err != nil {
					return err
				}
				in.Platforms = []cliclient.PlatformInput{{Platform: pl, Storefront: sf, OwnershipStatus: string(enum.OwnershipOwned)}}
			}

			ug, err := c.CreateUserGame(cmd.Context(), p.Key, in)
			if err != nil {
				return fmt.Errorf("add game failed: %w", err)
			}
			fmt.Fprintf(out, "Added %q (%s).\n", cand.Title, ug.ID)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&status, "status", string(enum.PlayStatusNotStarted), "Initial play status")
	f.StringVar(&platform, "platform", "", "Platform slug, optionally platform/storefront")
	f.StringVar(&storefront, "storefront", "", "Storefront slug (overrides platform/storefront)")
	f.StringVar(&notes, "notes", "", "Personal notes, as HTML, e.g. \"<p>Loved it</p>\"; markup the notes editor does not write is removed")
	f.BoolVar(&wishlist, "wishlist", false, "Add to the wishlist instead of the library")
	f.BoolVar(&loved, "loved", false, "Mark as loved")
	f.IntVar(&rating, "rating", 0, "Personal rating 1–5")
	return cmd
}

// resolveIGDBCandidate finds the IGDB game to add by searching for the query
// (backend ID inference included); an ambiguous search goes to chooseMatch.
func resolveIGDBCandidate(cmd *cobra.Command, c *cliclient.Client, key, query string) (*cliclient.IGDBCandidate, error) {
	games, err := clientops.FindIGDBCandidates(cmd.Context(), c, key, query)
	if err != nil {
		return nil, err
	}
	return chooseMatch(cmd, query, games, matchText[cliclient.IGDBCandidate]{
		none:  "no IGDB results for %q",
		noun:  "IGDB games",
		rerun: "igdb:<id>",
		listed: func(g *cliclient.IGDBCandidate) string {
			return fmt.Sprintf("%d  %s", g.IgdbID, igdbLine(g))
		},
		picked: igdbLine,
		prompt: "Select a game",
	})
}

// igdbLine is an IGDB match's title and release date, marked when the game is
// already in the library.
func igdbLine(g *cliclient.IGDBCandidate) string {
	marker := ""
	if g.UserGameID != nil {
		marker = " (in library)"
	}
	return fmt.Sprintf("%s  %s%s", g.Title, g.ReleaseDate, marker)
}
