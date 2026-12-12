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
	Platforms  []string `json:"platforms,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

func briefOf(u *cliclient.UserGame) gameBrief {
	b := gameBrief{ID: u.ID, Title: u.Title(), Rating: u.PersonalRating,
		Hours: u.HoursPlayed, Wishlist: u.IsWishlisted}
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
			ID:              p.ID,
			Platform:        p.Platform,
			Storefront:      p.Storefront,
			HoursPlayed:     p.HoursPlayed,
			OwnershipStatus: p.OwnershipStatus,
		}
		d.PlatRows = append(d.PlatRows, row)
	}
	return d
}

type gameListInput struct {
	Q               string `json:"q,omitempty" jsonschema:"free-text title search"`
	PlayStatus      string `json:"play_status,omitempty" jsonschema:"filter by play status: not_started, in_progress, completed, mastered, dominated, shelved, dropped, replay"`
	OwnershipStatus string `json:"ownership_status,omitempty" jsonschema:"filter by ownership status"`
	Wishlist        *bool  `json:"wishlist,omitempty" jsonschema:"true = only wishlisted, false = only library"`
	Genre           string `json:"genre,omitempty"`
	Platform        string `json:"platform,omitempty"`
	Storefront      string `json:"storefront,omitempty"`
	SortBy          string `json:"sort_by,omitempty"`
	SortOrder       string `json:"sort_order,omitempty"`
	Page            int    `json:"page,omitempty"`
	PerPage         int    `json:"per_page,omitempty" jsonschema:"page size, max 500"`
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
	Game       *gameDetail `json:"game,omitempty"`
	Candidates []gameBrief `json:"candidates,omitempty"`
	Message    string      `json:"message,omitempty"`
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
	Updated    []gameBrief `json:"updated,omitempty"`
	Removed    []gameBrief `json:"removed,omitempty"`
	Candidates []gameBrief `json:"candidates,omitempty"`
	Message    string      `json:"message,omitempty"`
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

// igdbCandidateBrief is the concise IGDB projection returned when a title search
// is ambiguous (multiple results). It uses igdb_id (int) and release_date to
// help MCP consumers distinguish candidates without confusing play-status fields.
type igdbCandidateBrief struct {
	IgdbID      int    `json:"igdb_id"`
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date,omitempty"`
}

// gameAddOutput is the output for game_add.
type gameAddOutput struct {
	Game       *gameBrief           `json:"game,omitempty"`
	Candidates []igdbCandidateBrief `json:"candidates,omitempty"`
	Message    string               `json:"message,omitempty"`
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

// mcpResolveEditTargets resolves game targets from refs or filter for edit/rm tools.
// Returns candidates (no mutation) if any ref is ambiguous or zero. A filter
// matching more than one page of games returns a message and no games: unlike
// the CLI's warning, an agent told to "re-run for the rest" would loop on the
// same first page whenever the edit doesn't move games out of the filter (#1252).
func mcpResolveEditTargets(ctx context.Context, c *cliclient.Client, key string, refs []string, filter *gameEditFilter) (games []cliclient.UserGame, candidates []gameBrief, msg string, err error) {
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
	// resolve each ref individually; collect ambiguous matches as candidates
	var all []cliclient.UserGame
	for _, ref := range refs {
		matches, err := clientops.FindUserGamesByRef(ctx, c, key, ref)
		if err != nil {
			return nil, nil, "", err
		}
		switch len(matches) {
		case 0:
			return nil, nil, fmt.Sprintf("no game matching %q in your library", ref), nil
		case 1:
			all = append(all, matches[0])
		default:
			cands := make([]gameBrief, len(matches))
			for i := range matches {
				cands[i] = briefOf(&matches[i])
			}
			return nil, cands, fmt.Sprintf("%q matches %d games; call again with one of these ids", ref, len(matches)), nil
		}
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

	addTool(s, &mcp.Tool{Name: "game_show", Description: "Show full detail for one game (by id or title). If the title matches multiple games, returns the matching games in `candidates` to choose from."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameShowInput) (*mcp.CallToolResult, gameShowOutput, error) {
			key := apiKey(ctx)
			games, err := clientops.FindUserGamesByRef(ctx, c, key, in.Ref)
			if err != nil {
				return nil, gameShowOutput{}, toolError("game_show", err)
			}
			switch len(games) {
			case 0:
				return nil, gameShowOutput{}, fmt.Errorf("game_show: no game matching %q in your library", in.Ref)
			case 1:
				d := detailOf(&games[0])
				return nil, gameShowOutput{Game: &d}, nil
			default:
				candidates := make([]gameBrief, len(games))
				for i := range games {
					candidates[i] = briefOf(&games[i])
				}
				return nil, gameShowOutput{
					Candidates: candidates,
					Message:    fmt.Sprintf("%q matches %d games; call again with one of these ids", in.Ref, len(games)),
				}, nil
			}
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

	addTool(s, &mcp.Tool{Name: "game_add", Description: "Add a game to the collection via IGDB lookup. Provide title or igdb_id. If title matches multiple IGDB games, returns them in `candidates` with their igdb_id — call again with igdb_id to proceed."},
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
			cands, err := clientops.FindIGDBCandidates(ctx, c, key, query)
			if err != nil {
				return nil, gameAddOutput{}, toolError("game_add", err)
			}
			if len(cands) == 0 {
				if in.IgdbID != 0 {
					return nil, gameAddOutput{}, fmt.Errorf("game_add: no IGDB game with id %d", in.IgdbID)
				}
				return nil, gameAddOutput{}, fmt.Errorf("game_add: no IGDB results for %q", in.Title)
			}
			if len(cands) > 1 {
				briefs := make([]igdbCandidateBrief, len(cands))
				for i, g := range cands {
					briefs[i] = igdbCandidateBrief{IgdbID: g.IgdbID, Title: g.Title, ReleaseDate: g.ReleaseDate}
				}
				return nil, gameAddOutput{
					Candidates: briefs,
					Message:    fmt.Sprintf("%q matches %d IGDB games; call again with igdb_id", in.Title, len(cands)),
				}, nil
			}
			chosen := &cands[0]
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

	addTool(s, &mcp.Tool{Name: "game_edit", Description: "Edit one or more games in the collection (status, rating, notes, platforms, tags). Use refs (ids/title substrings) or filter. Ambiguous refs return the matching games in `candidates` — call again with the id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameEditInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			if len(in.Refs) == 0 && in.Filter == nil {
				return nil, gameWriteOutput{}, fmt.Errorf("game_edit: provide refs or filter")
			}
			games, cands, msg, err := mcpResolveEditTargets(ctx, c, key, in.Refs, in.Filter)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_edit", err)
			}
			if cands != nil || msg != "" {
				return nil, gameWriteOutput{Candidates: cands, Message: msg}, nil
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

	addTool(s, &mcp.Tool{Name: "game_acquire", Description: "Acquire a wishlisted game: move it into the library with a copy on the given platform. Ref is a game id or title substring."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in gameAcquireInput) (*mcp.CallToolResult, gameWriteOutput, error) {
			key := apiKey(ctx)
			if in.Platform == "" {
				return nil, gameWriteOutput{}, fmt.Errorf("game_acquire: platform is required")
			}
			plat, _ := clientops.SplitPlatform(in.Platform)
			if err := clientops.ValidatePlatform(ctx, c, key, plat); err != nil {
				return nil, gameWriteOutput{}, toolError("game_acquire", err)
			}
			matches, err := clientops.FindUserGamesByRef(ctx, c, key, in.Ref)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_acquire", err)
			}
			if len(matches) == 0 {
				return nil, gameWriteOutput{}, fmt.Errorf("game_acquire: no game matching %q", in.Ref)
			}
			if len(matches) > 1 {
				cands := make([]gameBrief, len(matches))
				for i := range matches {
					cands[i] = briefOf(&matches[i])
				}
				return nil, gameWriteOutput{
					Candidates: cands,
					Message:    fmt.Sprintf("%q matches %d games; call again with one of these ids", in.Ref, len(matches)),
				}, nil
			}
			u := &matches[0]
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
			games, cands, msg, err := mcpResolveEditTargets(ctx, c, key, in.Refs, in.Filter)
			if err != nil {
				return nil, gameWriteOutput{}, toolError("game_rm", err)
			}
			if cands != nil || msg != "" {
				return nil, gameWriteOutput{Candidates: cands, Message: msg}, nil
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
}
