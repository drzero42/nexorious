package mcptools

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
	"github.com/drzero42/nexorious/internal/enum"
)

// gameBrief is the concise list projection (human fields + id for chaining).
type gameBrief struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	PlayStatus string   `json:"play_status,omitempty"`
	Rating     *int     `json:"rating,omitempty"`
	Hours      float64  `json:"hours_played"`
	Wishlist   bool     `json:"wishlist"`
	Cover      string   `json:"cover" jsonschema:"whose cover the user sees: custom (their own image), igdb, or none"`
	Platforms  []string `json:"platforms,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	// AchievementProgress is null for a game without achievement counts.
	AchievementProgress *cliclient.AchievementProgress `json:"achievement_progress" jsonschema:"achievements unlocked out of the total, from the game's Copy with the highest share unlocked; null when no Copy has achievement counts"`
}

func briefOf(u *cliclient.UserGame) gameBrief {
	b := gameBrief{ID: u.ID, Title: u.Title(), Rating: u.PersonalRating,
		Hours: u.HoursPlayed, Wishlist: u.IsWishlisted, Cover: u.CoverSource, AchievementProgress: u.AchievementProgress}
	if u.PlayStatus != nil {
		b.PlayStatus = *u.PlayStatus
	}
	for i := range u.Platforms {
		if u.Platforms[i].Platform != nil {
			b.Platforms = append(b.Platforms, *u.Platforms[i].Platform)
		}
	}
	for _, t := range u.Tags {
		b.Tags = append(b.Tags, t.Name)
	}
	return b
}

// gamePlatformDetail is one platform row in a full game detail.
type gamePlatformDetail struct {
	ID              string   `json:"id"`
	Platform        *string  `json:"platform,omitempty"`
	Storefront      *string  `json:"storefront,omitempty"`
	HoursPlayed     *float64 `json:"hours_played,omitempty"`
	OwnershipStatus *string  `json:"ownership_status,omitempty"`
	// The Copy's achievement counts, absent when its Storefront gave none.
	AchievementsUnlocked *int `json:"achievements_unlocked,omitempty"`
	AchievementsTotal    *int `json:"achievements_total,omitempty"`
}

// gameDetail is the full projection for game_show.
type gameDetail struct {
	gameBrief
	Notes    *string              `json:"notes,omitempty" jsonschema:"personal notes as HTML"`
	IsLoved  bool                 `json:"is_loved"`
	PlatRows []gamePlatformDetail `json:"platform_rows,omitempty"`
}

func detailOf(u *cliclient.UserGame) gameDetail {
	d := gameDetail{gameBrief: briefOf(u), Notes: u.PersonalNotes, IsLoved: u.IsLoved}
	for _, p := range u.Platforms {
		row := gamePlatformDetail{
			ID:                   p.ID,
			Platform:             p.Platform,
			Storefront:           p.Storefront,
			HoursPlayed:          p.HoursPlayed,
			OwnershipStatus:      p.OwnershipStatus,
			AchievementsUnlocked: p.AchievementsUnlocked,
			AchievementsTotal:    p.AchievementsTotal,
		}
		d.PlatRows = append(d.PlatRows, row)
	}
	return d
}

type gameListInput struct {
	Q                      string   `json:"q,omitempty" jsonschema:"words from the title in any order, ignoring case, accents, punctuation and spaces, and a number also finds its Roman numeral and the reverse; also finds a phrase in the personal notes"`
	PlayStatus             string   `json:"play_status,omitempty" jsonschema:"filter by play status: not_started, in_progress, completed, mastered, dominated, shelved, dropped, not_interested, replay"`
	OwnershipStatus        string   `json:"ownership_status,omitempty" jsonschema:"filter by ownership status"`
	Wishlist               *bool    `json:"wishlist,omitempty" jsonschema:"true = only wishlisted, false = only library"`
	Genre                  string   `json:"genre,omitempty"`
	Platform               string   `json:"platform,omitempty"`
	Storefront             string   `json:"storefront,omitempty"`
	InPool                 []string `json:"in_pool,omitempty" jsonschema:"pool names or ids: only games in any of these pools"`
	NoPool                 bool     `json:"no_pool,omitempty" jsonschema:"only games in none of your pools; with in_pool, games matching either"`
	HasAchievements        bool     `json:"has_achievements,omitempty" jsonschema:"true = only games with achievement counts (Achievement progress); there is no false, as a game without counts may still have achievements"`
	AchievementsMissingMin *int     `json:"achievements_missing_min,omitempty" jsonschema:"minimum achievements missing, a whole number from 0, inclusive; 1 = not at 100%"`
	AchievementsMissingMax *int     `json:"achievements_missing_max,omitempty" jsonschema:"maximum achievements missing, a whole number from 0, inclusive; 0 = at 100%"`
	AchievementPctMin      *float64 `json:"achievement_pct_min,omitempty" jsonschema:"minimum percentage of achievements unlocked, 0-100, inclusive"`
	AchievementPctMax      *float64 `json:"achievement_pct_max,omitempty" jsonschema:"maximum percentage of achievements unlocked, 0-100, inclusive; 10 = barely started"`
	SortBy                 string   `json:"sort_by,omitempty" jsonschema:"sort field: title, created_at, updated_at, play_status, personal_rating, is_loved, release_date, hours_played, howlongtobeat_main, rating_average, achievement_pct or achievements_missing (games without achievement counts sort last)"`
	SortOrder              string   `json:"sort_order,omitempty"`
	Page                   int      `json:"page,omitempty"`
	PerPage                int      `json:"per_page,omitempty" jsonschema:"page size, max 500"`
}

type gameListOutput struct {
	Games []gameBrief `json:"games"`
	Total int         `json:"total"`
	Page  int         `json:"page"`
	Pages int         `json:"pages"`
}

type gameShowInput struct {
	Ref string `json:"ref" jsonschema:"game id (UUID) or title substring"`
}

type gameShowOutput struct {
	Game    *gameDetail `json:"game,omitempty"`
	Matches []gameBrief `json:"matches,omitempty"`
	Message string      `json:"message,omitempty"`
}

type gameCoverInput struct {
	Ref string `json:"ref" jsonschema:"game id (UUID) or title substring"`
}

type gameCoverSetOutput struct {
	Game *gameBrief `json:"game,omitempty" jsonschema:"the game the link sets the cover of, as it is before the upload"`
	// UploadURL needs no other sign-in, so it is a secret until it expires.
	UploadURL string      `json:"upload_url,omitempty" jsonschema:"POST the image here as the multipart form field file; no API key needed"`
	ExpiresAt string      `json:"expires_at,omitempty" jsonschema:"when the link stops working"`
	Matches   []gameBrief `json:"matches,omitempty"`
	Message   string      `json:"message,omitempty"`
}

type gameFiltersOutput struct {
	PlayStatuses       []string `json:"play_statuses"`
	OwnershipStatuses  []string `json:"ownership_statuses"`
	Platforms          []string `json:"platforms"`
	Storefronts        []string `json:"storefronts"`
	Genres             []string `json:"genres"`
	GameModes          []string `json:"game_modes"`
	Themes             []string `json:"themes"`
	PlayerPerspectives []string `json:"player_perspectives"`
}

// gameEditInput is the input schema for game_edit.
type gameEditInput struct {
	Refs          []string        `json:"refs,omitempty" jsonschema:"one or more game titles or ids"`
	Filter        *gameEditFilter `json:"filter,omitempty" jsonschema:"select games by filter instead of refs (not both); refused with nothing changed if it matches more than 200 games"`
	PlayStatus    string          `json:"play_status,omitempty"`
	Rating        *int            `json:"rating,omitempty"`
	Loved         *bool           `json:"loved,omitempty"`
	Notes         *string         `json:"notes,omitempty" jsonschema:"replaces the personal notes as HTML, e.g. <p>Loved it</p>; markup the notes editor does not write (scripts, styles, event handlers) is removed when stored"`
	AddPlatform   string          `json:"add_platform,omitempty" jsonschema:"platform[/storefront] to add"`
	RmPlatform    string          `json:"rm_platform,omitempty"`
	Hours         *float64        `json:"hours,omitempty"`
	HoursPlatform string          `json:"hours_platform,omitempty"`
	AddTags       []string        `json:"add_tags,omitempty"`
	RmTags        []string        `json:"rm_tags,omitempty"`
}

// gameEditFilter selects games by server-side filter criteria.
type gameEditFilter struct {
	PlayStatus string `json:"play_status,omitempty"`
	Tag        string `json:"tag,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Wishlist   *bool  `json:"wishlist,omitempty"`
}

// gameWriteOutput is the standard output for write tools (edit, rm, acquire).
type gameWriteOutput struct {
	Updated []gameBrief `json:"updated,omitempty"`
	Removed []gameBrief `json:"removed,omitempty"`
	Matches []gameBrief `json:"matches,omitempty"`
	Message string      `json:"message,omitempty"`
}

// gameAddInput is the input schema for game_add.
type gameAddInput struct {
	Title      string  `json:"title,omitempty" jsonschema:"IGDB title to search (mutually exclusive with igdb_id)"`
	IgdbID     int     `json:"igdb_id,omitempty" jsonschema:"exact IGDB game id (skips title search)"`
	PlayStatus string  `json:"play_status,omitempty"`
	Platform   string  `json:"platform,omitempty" jsonschema:"platform[/storefront] slug"`
	Storefront string  `json:"storefront,omitempty" jsonschema:"storefront slug (overrides platform/storefront)"`
	Notes      *string `json:"notes,omitempty" jsonschema:"personal notes as HTML, e.g. <p>Loved it</p>; markup the notes editor does not write (scripts, styles, event handlers) is removed when stored"`
	Wishlist   bool    `json:"wishlist,omitempty"`
	Loved      bool    `json:"loved,omitempty"`
	Rating     *int    `json:"rating,omitempty"`
}

// igdbMatchBrief is the concise IGDB projection returned when a title search
// is ambiguous (multiple results). It uses igdb_id (int) and release_date to
// help MCP consumers tell the matches apart without confusing play-status fields.
type igdbMatchBrief struct {
	IgdbID      int    `json:"igdb_id"`
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date,omitempty"`
}

// gameAddOutput is the output for game_add.
type gameAddOutput struct {
	Game    *gameBrief       `json:"game,omitempty"`
	Matches []igdbMatchBrief `json:"matches,omitempty"`
	Message string           `json:"message,omitempty"`
}

// gameAcquireInput is the input schema for game_acquire.
type gameAcquireInput struct {
	Ref             string `json:"ref" jsonschema:"game id (UUID) or title substring"`
	Platform        string `json:"platform" jsonschema:"platform[/storefront] slug (required)"`
	Storefront      string `json:"storefront,omitempty" jsonschema:"storefront slug (overrides platform/storefront)"`
	OwnershipStatus string `json:"ownership_status,omitempty"`
}

// gameRmInput is the input schema for game_rm.
type gameRmInput struct {
	Refs   []string        `json:"refs,omitempty" jsonschema:"one or more game titles or ids"`
	Filter *gameEditFilter `json:"filter,omitempty" jsonschema:"select games by filter instead of refs (not both); refused with nothing changed if it matches more than 200 games"`
}

// resolveGameRef resolves ref to one library game. A ref that matches no game,
// or several, gives a nil game and a message for the agent instead, with
// several also the matches to choose from.
func resolveGameRef(ctx context.Context, c *cliclient.Client, key, ref string) (game *cliclient.UserGame, matches []gameBrief, msg string, err error) {
	found, err := clientops.FindUserGamesByRef(ctx, c, key, ref)
	if err != nil {
		return nil, nil, "", err
	}
	switch len(found) {
	case 0:
		return nil, nil, fmt.Sprintf("no game matching %q in your library", ref), nil
	case 1:
		return &found[0], nil, "", nil
	}
	matches = make([]gameBrief, len(found))
	for i := range found {
		matches[i] = briefOf(&found[i])
	}
	return nil, matches, fmt.Sprintf("%q matches %d games; call again with one of these ids", ref, len(found)), nil
}

// resolveSingleGame is resolveGameRef for a tool that acts on one game: a ref
// that matches no game is a tool error.
func resolveSingleGame(ctx context.Context, c *cliclient.Client, key, ref, tool string) (game *cliclient.UserGame, matches []gameBrief, msg string, err error) {
	game, matches, msg, err = resolveGameRef(ctx, c, key, ref)
	if err != nil {
		return nil, nil, "", toolError(tool, err)
	}
	if game == nil && matches == nil {
		return nil, nil, "", fmt.Errorf("%s: %s", tool, msg)
	}
	return game, matches, msg, nil
}

// resolveGameIDs resolves each ref to a library game's id. A ref that matches
// no game or several stops it with resolveGameRef's message (no mutation).
func resolveGameIDs(ctx context.Context, c *cliclient.Client, key string, refs []string) (ids []string, matches []gameBrief, msg string, err error) {
	games, matches, msg, err := mcpResolveEditTargets(ctx, c, key, refs, nil)
	if err != nil || msg != "" {
		return nil, matches, msg, err
	}
	ids = make([]string, len(games))
	for i := range games {
		ids[i] = games[i].ID
	}
	return ids, nil, "", nil
}

// mcpResolveEditTargets resolves game targets from refs or filter for edit/rm
// tools. A ref that matches no game or several stops it with resolveGameRef's
// message (no mutation). A filter matching more than one page of games returns
// a message and no games: unlike the CLI's warning, an agent told to "re-run
// for the rest" would loop on the same first page whenever the edit doesn't
// move games out of the filter (#1252).
func mcpResolveEditTargets(ctx context.Context, c *cliclient.Client, key string, refs []string, filter *gameEditFilter) (games []cliclient.UserGame, matches []gameBrief, msg string, err error) {
	if filter != nil && len(refs) > 0 {
		return nil, nil, "", errors.New("pass refs or filter, not both")
	}
	if filter != nil {
		f := clientops.GameFilter{
			Status:   filter.PlayStatus,
			Tag:      filter.Tag,
			Platform: filter.Platform,
		}
		if filter.Wishlist != nil {
			f.Wishlist = *filter.Wishlist
			f.WishlistSet = true
		}
		gs, total, err := clientops.GamesByFilter(ctx, c, key, f)
		if err != nil {
			return nil, nil, "", err
		}
		if total > len(gs) {
			return nil, nil, fmt.Sprintf("filter matches %d games, more than the %d one call can change; nothing was changed. Narrow the filter (or pass refs) and call again", total, len(gs)), nil
		}
		return gs, nil, "", nil
	}
	var all []cliclient.UserGame
	for _, ref := range refs {
		g, matches, msg, err := resolveGameRef(ctx, c, key, ref)
		if g == nil {
			return nil, matches, msg, err
		}
		all = append(all, *g)
	}
	return all, nil, "", nil
}

func registerGameTools(s *toolSet, c *cliclient.Client, apiKey KeyFunc) {
	addTool(s, &mcp.Tool{Name: "game_list", Description: "List/search the collection (concise projection)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameListInput) (*mcp.CallToolResult, gameListOutput, error) {
			key := apiKey(ctx)
			params := url.Values{}
			clientops.SetIf(params, "q", in.Q)
			clientops.SetIf(params, "play_status", in.PlayStatus)
			clientops.SetIf(params, "ownership_status", in.OwnershipStatus)
			clientops.SetIf(params, "genre", in.Genre)
			clientops.SetIf(params, "platform", in.Platform)
			clientops.SetIf(params, "storefront", in.Storefront)
			clientops.SetIf(params, "sort_by", in.SortBy)
			clientops.SetIf(params, "sort_order", in.SortOrder)
			if in.Wishlist != nil {
				params.Set("wishlist", strconv.FormatBool(*in.Wishlist))
			}
			clientops.SetAchievementFacets(params, clientops.AchievementFacets{
				HasAchievements:        in.HasAchievements,
				AchievementsMissingMin: in.AchievementsMissingMin,
				AchievementsMissingMax: in.AchievementsMissingMax,
				AchievementPctMin:      in.AchievementPctMin,
				AchievementPctMax:      in.AchievementPctMax,
			})
			if err := clientops.SetPoolFacet(ctx, c, key, in.InPool, in.NoPool, params); err != nil {
				return nil, gameListOutput{}, toolError("game_list", err)
			}
			if in.Page > 0 {
				params.Set("page", strconv.Itoa(in.Page))
			}
			if in.PerPage > 0 {
				params.Set("per_page", strconv.Itoa(in.PerPage))
			}
			res, err := c.ListUserGames(ctx, key, params)
			if err != nil {
				return nil, gameListOutput{}, toolError("game_list", err)
			}
			out := gameListOutput{Total: res.Total, Page: res.Page, Pages: res.Pages}
			for i := range res.UserGames {
				out.Games = append(out.Games, briefOf(&res.UserGames[i]))
			}
			return nil, out, nil
		})

	addTool(s, &mcp.Tool{Name: "game_show", Description: "Show full detail for one game (by id or title). If the title matches multiple games, returns the matching games in `matches` to choose from."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameShowInput) (*mcp.CallToolResult, gameShowOutput, error) {
			g, matches, msg, err := resolveSingleGame(ctx, c, apiKey(ctx), in.Ref, "game_show")
			if g == nil {
				return nil, gameShowOutput{Matches: matches, Message: msg}, err
			}
			d := detailOf(g)
			return nil, gameShowOutput{Game: &d}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_stats", Description: "Return aggregate collection statistics (total games, completion rate, hours, rating, breakdown by status/platform/genre)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, *cliclient.CollectionStats, error) {
			key := apiKey(ctx)
			stats, err := c.GetCollectionStats(ctx, key)
			if err != nil {
				return nil, nil, toolError("game_stats", err)
			}
			return nil, stats, nil
		})

	addTool(s, &mcp.Tool{Name: "game_filters", Description: "Return valid values for every game_list filter and the platform slugs accepted by game_add/edit/acquire: play/ownership statuses, platforms, storefronts, and library-derived genre/game-mode/theme/perspective facets."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, gameFiltersOutput, error) {
			key := apiKey(ctx)
			opts, err := c.GetFilterOptions(ctx, key)
			if err != nil {
				return nil, gameFiltersOutput{}, toolError("game_filters (filter-options)", err)
			}
			storefronts, err := c.ListStorefronts(ctx, key)
			if err != nil {
				return nil, gameFiltersOutput{}, toolError("game_filters (storefronts)", err)
			}
			sfSlugs := make([]string, len(storefronts))
			for i, sf := range storefronts {
				sfSlugs[i] = sf.Name
			}
			platforms, err := c.ListPlatforms(ctx, key)
			if err != nil {
				return nil, gameFiltersOutput{}, toolError("game_filters (platforms)", err)
			}
			platSlugs := make([]string, len(platforms))
			for i, p := range platforms {
				platSlugs[i] = p.Name
			}
			out := gameFiltersOutput{
				PlayStatuses:       enum.AllPlayStatuses(),
				OwnershipStatuses:  enum.AllOwnershipStatuses(),
				Platforms:          platSlugs,
				Storefronts:        sfSlugs,
				Genres:             opts.Genres,
				GameModes:          opts.GameModes,
				Themes:             opts.Themes,
				PlayerPerspectives: opts.PlayerPerspectives,
			}
			return nil, out, nil
		})

	addTool(s, &mcp.Tool{Name: "game_add", Description: "Add a game to the collection via IGDB lookup. Provide title or igdb_id. If title matches multiple IGDB games, returns them in `matches` with their igdb_id — call again with igdb_id to proceed."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameAddInput) (*mcp.CallToolResult, gameAddOutput, error) {
			key := apiKey(ctx)
			if in.IgdbID == 0 && in.Title == "" {
				return nil, gameAddOutput{}, fmt.Errorf("game_add: provide title or igdb_id")
			}
			// Validate the platform up front so an invalid slug fails fast with an
			// actionable error instead of a FK 500 after the IGDB import.
			if in.Platform != "" {
				pl, _ := clientops.SplitPlatform(in.Platform)
				if err := clientops.ValidatePlatform(ctx, c, key, pl); err != nil {
					return nil, gameAddOutput{}, toolError("game_add", err)
				}
			}
			// The backend performs ID inference, so route the structured igdb_id
			// field through the same query path as a title search.
			query := in.Title
			if in.IgdbID != 0 {
				query = fmt.Sprintf("igdb:%d", in.IgdbID)
			}
			found, err := clientops.FindIGDBCandidates(ctx, c, key, query)
			if err != nil {
				return nil, gameAddOutput{}, toolError("game_add", err)
			}
			if len(found) == 0 {
				if in.IgdbID != 0 {
					return nil, gameAddOutput{}, fmt.Errorf("game_add: no IGDB game with id %d", in.IgdbID)
				}
				return nil, gameAddOutput{}, fmt.Errorf("game_add: no IGDB results for %q", in.Title)
			}
			if len(found) > 1 {
				matches := make([]igdbMatchBrief, len(found))
				for i, g := range found {
					matches[i] = igdbMatchBrief{IgdbID: g.IgdbID, Title: g.Title, ReleaseDate: g.ReleaseDate}
				}
				return nil, gameAddOutput{
					Matches: matches,
					Message: fmt.Sprintf("%q matches %d IGDB games; call again with igdb_id", in.Title, len(found)),
				}, nil
			}
			chosen := &found[0]
			if _, err := c.ImportIGDBGame(ctx, key, chosen.IgdbID); err != nil {
				return nil, gameAddOutput{}, toolError("game_add (import)", err)
			}
			status := in.PlayStatus
			if status == "" {
				status = string(enum.PlayStatusNotStarted)
			}
			input := cliclient.CreateUserGameInput{
				GameID:         chosen.IgdbID,
				PlayStatus:     status,
				IsLoved:        in.Loved,
				IsWishlisted:   in.Wishlist,
				PersonalRating: in.Rating,
				PersonalNotes:  in.Notes,
			}
			if in.Platform != "" {
				pl, sf := clientops.SplitPlatform(in.Platform)
				if in.Storefront != "" {
					sf = in.Storefront
				}
				input.Platforms = []cliclient.PlatformInput{{Platform: pl, Storefront: sf, OwnershipStatus: string(enum.OwnershipOwned)}}
			}
			ug, err := c.CreateUserGame(ctx, key, input)
			if err != nil {
				return nil, gameAddOutput{}, toolError("game_add (create)", err)
			}
			b := briefOf(ug)
			return nil, gameAddOutput{Game: &b}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_edit", Description: "Edit one or more games in the collection (status, rating, notes, platforms, tags). Use refs (ids/title substrings) or filter. Ambiguous refs return the matching games in `matches` — call again with the id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameEditInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			if len(in.Refs) == 0 && in.Filter == nil {
				return nil, gameWriteOutput{}, fmt.Errorf("game_edit: provide refs or filter")
			}
			games, matches, msg, err := mcpResolveEditTargets(ctx, c, key, in.Refs, in.Filter)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_edit", err)
			}
			if msg != "" {
				return nil, gameWriteOutput{Matches: matches, Message: msg}, nil
			}
			opts := clientops.EditOpts{
				Status:        in.PlayStatus,
				StatusSet:     in.PlayStatus != "",
				AddPlatform:   in.AddPlatform,
				RmPlatform:    in.RmPlatform,
				HoursPlatform: in.HoursPlatform,
				AddTags:       in.AddTags,
				RmTags:        in.RmTags,
			}
			if in.Rating != nil {
				opts.Rating = *in.Rating
				opts.RatingSet = true
			}
			if in.Notes != nil {
				opts.Notes = *in.Notes
				opts.NotesSet = true
			}
			if in.Hours != nil {
				opts.Hours = *in.Hours
				opts.HoursSet = true
			}
			if in.Loved != nil {
				if *in.Loved {
					opts.Loved = true
				} else {
					opts.NoLoved = true
				}
			}
			updated := make([]gameBrief, 0, len(games))
			for i := range games {
				u := &games[i]
				if err := clientops.EditOne(ctx, c, key, u, opts); err != nil {
					return nil, gameWriteOutput{}, toolError(fmt.Sprintf("game_edit %q", u.Title()), err)
				}
				// u is the pre-edit snapshot; report the game as it is now.
				fresh, err := c.GetUserGame(ctx, key, u.ID)
				if err != nil {
					return nil, gameWriteOutput{}, toolError(fmt.Sprintf("game_edit %q (edit applied; re-reading it failed)", u.Title()), err)
				}
				updated = append(updated, briefOf(fresh))
			}
			return nil, gameWriteOutput{Updated: updated}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_acquire", Description: "Move a wishlisted game to the library, with a copy on the given platform. Ref is a game id or title substring."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameAcquireInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			if in.Platform == "" {
				return nil, gameWriteOutput{}, fmt.Errorf("game_acquire: platform is required")
			}
			plat, _ := clientops.SplitPlatform(in.Platform)
			if err := clientops.ValidatePlatform(ctx, c, key, plat); err != nil {
				return nil, gameWriteOutput{}, toolError("game_acquire", err)
			}
			u, matches, msg, err := resolveSingleGame(ctx, c, key, in.Ref, "game_acquire")
			if u == nil {
				return nil, gameWriteOutput{Matches: matches, Message: msg}, err
			}
			pl, sf := clientops.SplitPlatform(in.Platform)
			if in.Storefront != "" {
				sf = in.Storefront
			}
			ownership := in.OwnershipStatus
			if ownership == "" {
				ownership = string(enum.OwnershipOwned)
			}
			ug, err := c.MoveToLibrary(ctx, key, u.ID, []cliclient.PlatformInput{
				{Platform: pl, Storefront: sf, OwnershipStatus: ownership},
			})
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_acquire", err)
			}
			b := briefOf(ug)
			return nil, gameWriteOutput{Updated: []gameBrief{b}}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_rm", Description: "Remove games from the collection. Use refs (ids/title substrings) or filter. No confirmation is required — the call is the intent."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameRmInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			if len(in.Refs) == 0 && in.Filter == nil {
				return nil, gameWriteOutput{}, fmt.Errorf("game_rm: provide refs or filter")
			}
			games, matches, msg, err := mcpResolveEditTargets(ctx, c, key, in.Refs, in.Filter)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_rm", err)
			}
			if msg != "" {
				return nil, gameWriteOutput{Matches: matches, Message: msg}, nil
			}
			removed := make([]gameBrief, 0, len(games))
			for i := range games {
				u := &games[i]
				if err := c.DeleteUserGame(ctx, key, u.ID); err != nil {
					return nil, gameWriteOutput{}, toolError(fmt.Sprintf("game_rm %q", u.Title()), err)
				}
				removed = append(removed, briefOf(u))
			}
			return nil, gameWriteOutput{Removed: removed}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_cover_set", Description: "Set a custom cover, the user's own image shown instead of IGDB's cover, on one game. Takes no image: it returns a link to upload the image file to within about 10 minutes, and the cover changes once the file is uploaded, for example with `curl -F file=@cover.jpg '<upload_url>'`. You must be able to run a command or make an HTTP request. JPEG, PNG or still WebP, up to 10 MB; covers are shown 3:4. Ref is a game id or title substring."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameCoverInput) (*mcp.CallToolResult, gameCoverSetOutput, error) {
			key := apiKey(ctx)
			u, matches, msg, err := resolveSingleGame(ctx, c, key, in.Ref, "game_cover_set")
			if u == nil {
				return nil, gameCoverSetOutput{Matches: matches, Message: msg}, err
			}
			link, err := c.CreateCoverUploadLink(ctx, key, u.ID)
			if err != nil {
				return nil, gameCoverSetOutput{}, toolError("game_cover_set", err)
			}
			b := briefOf(u)
			return nil, gameCoverSetOutput{Game: &b, UploadURL: link.UploadURL, ExpiresAt: link.ExpiresAt}, nil
		})

	addTool(s, &mcp.Tool{Name: "game_cover_rm", Description: "Remove a game's custom cover, so the user sees IGDB's cover again. The image is not kept. Ref is a game id or title substring."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameCoverInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			u, matches, msg, err := resolveSingleGame(ctx, c, key, in.Ref, "game_cover_rm")
			if u == nil {
				return nil, gameWriteOutput{Matches: matches, Message: msg}, err
			}
			ug, err := c.RemoveCustomCover(ctx, key, u.ID)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_cover_rm", err)
			}
			return nil, gameWriteOutput{Updated: []gameBrief{briefOf(ug)}}, nil
		})
}
