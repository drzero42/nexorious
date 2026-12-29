package main

import (
	"fmt"
	"net/url"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
	"github.com/drzero42/nexorious/internal/cliui"
)

func newGameListCmd() *cobra.Command {
	var (
		status, ownership, tag, platform, storefront, genre string
		pool, sortBy, order                                 string
		inPools                                             []string
		wishlist, loved, hasNotes, noPool                   bool
		ratingMin, ratingMax, hoursMin, hoursMax            float64
		limit, page                                         int
		hasAchievements                                     bool
		missingMin, missingMax                              int
		pctMin, pctMax                                      float64
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List games in your collection",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}

			params := url.Values{}
			clientops.SetIf(params, "play_status", status)
			clientops.SetIf(params, "ownership_status", ownership)
			clientops.SetIf(params, "platform", platform)
			clientops.SetIf(params, "storefront", storefront)
			clientops.SetIf(params, "genre", genre)
			clientops.SetIf(params, "sort_by", sortBy)
			clientops.SetIf(params, "sort_order", order)
			if cmd.Flags().Changed("wishlist") {
				params.Set("wishlist", strconv.FormatBool(wishlist))
			}
			if cmd.Flags().Changed("loved") {
				params.Set("is_loved", strconv.FormatBool(loved))
			}
			if cmd.Flags().Changed("has-notes") {
				params.Set("has_notes", strconv.FormatBool(hasNotes))
			}
			if cmd.Flags().Changed("rating-min") {
				params.Set("rating_min", strconv.FormatFloat(ratingMin, 'f', -1, 64))
			}
			if cmd.Flags().Changed("rating-max") {
				params.Set("rating_max", strconv.FormatFloat(ratingMax, 'f', -1, 64))
			}
			if cmd.Flags().Changed("hours-min") {
				params.Set("time_to_beat_min", strconv.FormatFloat(hoursMin, 'f', -1, 64))
			}
			if cmd.Flags().Changed("hours-max") {
				params.Set("time_to_beat_max", strconv.FormatFloat(hoursMax, 'f', -1, 64))
			}
			achievements := clientops.AchievementFacets{HasAchievements: hasAchievements}
			if cmd.Flags().Changed("achievements-missing-min") {
				achievements.AchievementsMissingMin = &missingMin
			}
			if cmd.Flags().Changed("achievements-missing-max") {
				achievements.AchievementsMissingMax = &missingMax
			}
			if cmd.Flags().Changed("achievement-pct-min") {
				achievements.AchievementPctMin = &pctMin
			}
			if cmd.Flags().Changed("achievement-pct-max") {
				achievements.AchievementPctMax = &pctMax
			}
			clientops.SetAchievementFacets(params, achievements)
			if limit > 0 {
				params.Set("per_page", strconv.Itoa(limit))
			}
			if page > 0 {
				params.Set("page", strconv.Itoa(page))
			}
			if tag != "" {
				t, err := clientops.ResolveTagRef(cmd.Context(), c, p.Key, tag)
				if err != nil {
					return err
				}
				params.Set("tag", t.ID)
			}
			if err := clientops.SetPoolFacet(cmd.Context(), c, p.Key, inPools, noPool, params); err != nil {
				return err
			}
			if pool != "" {
				ref, err := resolvePoolRef(cmd, c, p.Key, pool)
				if err != nil {
					return err
				}
				params.Set("pool", ref.ID)
			}

			res, err := c.ListUserGames(cmd.Context(), p.Key, params)
			if err != nil {
				return fmt.Errorf("list games failed: %w", err)
			}

			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, res)
			}
			if flagBool(cmd, "quiet") {
				for i := range res.UserGames {
					fmt.Fprintln(out, res.UserGames[i].ID)
				}
				return nil
			}
			if len(res.UserGames) == 0 {
				fmt.Fprintln(out, "No games.")
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tTITLE\tSTATUS\tRATING\tHOURS\tACHIEVEMENTS\tCOVER\tPLATFORMS\tTAGS")
			for i := range res.UserGames {
				u := &res.UserGames[i]
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					u.ID, u.Title(), statusOf(u), ratingOf(u),
					strconv.FormatFloat(u.HoursPlayed, 'f', -1, 64), achievementsOf(u.AchievementProgress), coverOf(u), platformsOf(u), tagsOf(u))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			fmt.Fprintf(out, "\n%d of %d (page %d/%d)\n", len(res.UserGames), res.Total, max1(res.Page), max1(res.Pages))
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&status, "status", "", "Filter by play status")
	f.StringVar(&ownership, "ownership", "", "Filter by ownership status")
	f.StringVar(&tag, "tag", "", "Filter by tag id or name")
	f.StringVar(&platform, "platform", "", "Filter by platform slug")
	f.StringVar(&storefront, "storefront", "", "Filter by storefront slug")
	f.StringVar(&genre, "genre", "", "Filter by genre")
	f.StringVar(&pool, "pool", "", "List the Suggestions of a pool (name or id): the games matching its filter")
	f.StringArrayVar(&inPools, "in-pool", nil, "Filter by pool membership: a pool name or id (repeatable; matches any)")
	f.BoolVar(&noPool, "no-pool", false, "Filter: games in none of your pools (combines with --in-pool as either)")
	f.StringVar(&sortBy, "sort", "", "Sort field (title, created_at, personal_rating, hours_played, achievement_pct, achievements_missing, …)")
	f.StringVar(&order, "order", "", "Sort order (asc|desc)")
	f.BoolVar(&wishlist, "wishlist", false, "Show only wishlisted games")
	f.BoolVar(&loved, "loved", false, "Filter by loved")
	f.BoolVar(&hasNotes, "has-notes", false, "Filter by has-notes")
	f.Float64Var(&ratingMin, "rating-min", 0, "Minimum personal rating")
	f.Float64Var(&ratingMax, "rating-max", 0, "Maximum personal rating")
	f.Float64Var(&hoursMin, "hours-min", 0, "Minimum time-to-beat hours")
	f.Float64Var(&hoursMax, "hours-max", 0, "Maximum time-to-beat hours")
	f.BoolVar(&hasAchievements, "has-achievements", false, "Only games with Achievement progress (achievement counts from a Storefront)")
	f.IntVar(&missingMin, "achievements-missing-min", 0, "Minimum achievements missing (inclusive)")
	f.IntVar(&missingMax, "achievements-missing-max", 0, "Maximum achievements missing (inclusive; 0 = at 100%)")
	f.Float64Var(&pctMin, "achievement-pct-min", 0, "Minimum percentage of achievements unlocked, 0-100 (inclusive)")
	f.Float64Var(&pctMax, "achievement-pct-max", 0, "Maximum percentage of achievements unlocked, 0-100 (inclusive)")
	f.IntVar(&limit, "limit", 0, "Max results per page")
	f.IntVar(&page, "page", 0, "Page number")
	return cmd
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// achievementsOf is a game's Achievement progress as unlocked/total, or "-"
// when it has none.
func achievementsOf(p *cliclient.AchievementProgress) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%d/%d", p.Unlocked, p.Total)
}
