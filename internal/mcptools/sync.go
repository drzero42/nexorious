package mcptools

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
)

type syncStatusInput struct {
	Storefront string `json:"storefront,omitempty" jsonschema:"storefront slug; omit to list all configured storefronts and their slugs"`
}

type syncStatusOutput struct {
	// Single storefront status (when storefront was specified).
	Status *cliclient.SyncStatus `json:"status,omitempty"`
	// All storefront configs (when storefront was omitted).
	Configs []cliclient.SyncConfig `json:"configs,omitempty"`
}

type syncReviewInput struct {
	Storefront string `json:"storefront" jsonschema:"storefront slug to list the Unmatched external games of"`
}

// externalGameBrief is one entry of a storefront's External game list, or one
// match of an ambiguous ref: an entry, or (with only_this_edition) one
// edition, carrying its game's title and IGDB title so same-title games can be
// told apart.
type externalGameBrief struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	ExternalID     string   `json:"external_id"`
	Platforms      []string `json:"platforms"`
	IgdbTitle      *string  `json:"igdb_title,omitempty"`
	ResolvedIgdbID *int     `json:"resolved_igdb_id,omitempty"`
	StoreURL       *string  `json:"store_url,omitempty"`
	// SyncStatus is the entry's sync_status, in sync_review only.
	SyncStatus string `json:"sync_status,omitempty"`
	// Editions are the entry's editions, in sync_review only: the ids a
	// decision on one edition alone (only_this_edition) is sent to.
	Editions []externalEditionBrief `json:"editions,omitempty"`
}

// externalEditionBrief is one edition of an entry.
type externalEditionBrief struct {
	ID         string   `json:"id"`
	ExternalID string   `json:"external_id"`
	Platforms  []string `json:"platforms"`
	StoreURL   *string  `json:"store_url"`
}

// platformsOrEmpty keeps platforms in the output as an array, also when a
// game has none: the field is always present, and never null.
func platformsOrEmpty(p []string) []string {
	if p == nil {
		return []string{}
	}
	return p
}

// externalBriefOf is the brief of an entry, without its editions.
func externalBriefOf(eg *cliclient.ExternalGame) externalGameBrief {
	return externalGameBrief{
		ID:             eg.ID,
		Title:          eg.Title,
		ExternalID:     eg.ExternalID,
		Platforms:      platformsOrEmpty(eg.Platforms),
		IgdbTitle:      eg.IgdbTitle,
		ResolvedIgdbID: eg.ResolvedIgdbID,
		StoreURL:       eg.StoreURL,
	}
}

// reviewBriefOf is the brief of an entry with its sync_status and editions,
// for sync_review.
func reviewBriefOf(eg *cliclient.ExternalGame) externalGameBrief {
	b := externalBriefOf(eg)
	b.SyncStatus = eg.SyncStatus
	b.Editions = make([]externalEditionBrief, len(eg.Editions))
	for i, e := range eg.Editions {
		b.Editions[i] = externalEditionBrief{ID: e.ID, ExternalID: e.ExternalID, Platforms: platformsOrEmpty(e.Platforms), StoreURL: e.StoreURL}
	}
	return b
}

// matchBriefOf is the brief of one match of an ambiguous ref: its id,
// storefront id, platforms and store link (the edition's when it is one), with
// its entry's title and IGDB title.
func matchBriefOf(m clientops.ExternalCandidate) externalGameBrief {
	b := externalBriefOf(&m.Game)
	b.ID, b.ExternalID, b.Platforms, b.StoreURL = m.ID, m.ExternalID, platformsOrEmpty(m.Platforms), m.StoreURL
	return b
}

// mcpResolveExternalRef resolves an external-game ref within a storefront to
// the id a decision is sent to, and the entry's title
// (clientops.ResolveExternalDecision). On ambiguity or no match it returns
// matches/message for the agent to disambiguate, without mutating anything:
// one match per matching entry, or with onlyThisEdition one per edition of the
// matching entries.
func mcpResolveExternalRef(ctx context.Context, c *cliclient.Client, key, sf, ref string, onlyThisEdition bool) (id, title string, matches []externalGameBrief, msg string, err error) {
	target, found, err := clientops.ResolveExternalDecision(ctx, c, key, sf, ref, onlyThisEdition)
	if errors.Is(err, clientops.ErrNoExternalGame) {
		return "", "", nil, fmt.Sprintf("no external game matching %q in %s", ref, sf), nil
	}
	if err != nil {
		return "", "", nil, "", err
	}
	if found == nil {
		return target.ID, target.Title, nil, "", nil
	}
	matches = make([]externalGameBrief, len(found))
	for i := range found {
		matches[i] = matchBriefOf(found[i])
	}
	what := "external games"
	if onlyThisEdition {
		what = "editions"
	}
	return "", "", matches, fmt.Sprintf("%q matches %d %s; call again with one of these ids", ref, len(matches), what), nil
}

type syncRunInput struct {
	Storefront string `json:"storefront" jsonschema:"storefront slug to sync (call sync_status with no storefront to list valid slugs)"`
}

type syncJobOutput struct {
	JobID      string `json:"job_id,omitempty"`
	Storefront string `json:"storefront,omitempty"`
	Status     string `json:"status,omitempty"`
	Message    string `json:"message,omitempty"`
}

type syncStorefrontInput struct {
	Storefront string `json:"storefront" jsonschema:"storefront slug"`
}

type syncAckOutput struct {
	Storefront string `json:"storefront,omitempty"`
	Message    string `json:"message"`
}

type syncResolveInput struct {
	Storefront   string `json:"storefront" jsonschema:"storefront slug"`
	Ref          string `json:"ref" jsonschema:"external-game id or title"`
	IgdbID       int    `json:"igdb_id" jsonschema:"IGDB id to match this external game to"`
	OrphanAction string `json:"orphan_action,omitempty" jsonschema:"keep or remove: what to do with a library game the rematch would leave with no storefront link (required when it would)"`
	// OnlyThisEdition matches the one edition the ref names (#1452).
	OnlyThisEdition bool `json:"only_this_edition,omitempty" jsonschema:"match only the edition the ref names, not its other editions; ref must then be an edition's id (from an entry's editions) or a title with one edition"`
}

type syncSkipInput struct {
	Storefront      string `json:"storefront" jsonschema:"storefront slug"`
	Ref             string `json:"ref" jsonschema:"external-game id or title"`
	OnlyThisEdition bool   `json:"only_this_edition,omitempty" jsonschema:"skip only the edition the ref names, not its other editions; ref must then be an edition's id (from an entry's editions) or a title with one edition"`
}

type syncMatchOutput struct {
	Matches []externalGameBrief `json:"matches,omitempty"`
	Message string              `json:"message,omitempty"`
}

// syncReviewOutput lists the Unmatched entries. The field keeps its name from
// when it held the games in Pending review.
type syncReviewOutput struct {
	PendingReview []externalGameBrief `json:"pending_review"`
	Total         int                 `json:"total"`
}

func registerSyncTools(s *toolSet, c *cliclient.Client, apiKey KeyFunc) {
	addTool(s, &mcp.Tool{Name: "sync_status", Description: "Return sync status. Without a storefront, lists every storefront with its sync config: whether it is connected, whether its sign-in needs entering again, and whether this server cannot sync it. With a storefront slug, returns real-time status for that storefront."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncStatusInput) (*mcp.CallToolResult, syncStatusOutput, error) {
			key := apiKey(ctx)
			if in.Storefront == "" {
				configs, err := c.ListSyncConfigs(ctx, key)
				if err != nil {
					return nil, syncStatusOutput{}, toolError("sync_status", err)
				}
				return nil, syncStatusOutput{Configs: configs}, nil
			}
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncStatusOutput{}, toolError("sync_status", err)
			}
			status, err := c.GetSyncStatus(ctx, key, sf)
			if err != nil {
				return nil, syncStatusOutput{}, toolError("sync_status", err)
			}
			return nil, syncStatusOutput{Status: status}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_review", Description: "List a storefront's Unmatched external games (sync_status 'unmatched'): those no sync could match, unskipped before they were ever matched, or not yet reached by a sync, so an agent can help the user match them to IGDB entries or skip them. The next sync tries to match them again."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncReviewInput) (*mcp.CallToolResult, syncReviewOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncReviewOutput{}, toolError("sync_review", err)
			}
			all, err := c.ListExternalGames(ctx, key, sf)
			if err != nil {
				return nil, syncReviewOutput{}, toolError("sync_review", err)
			}
			games := clientops.Unmatched(all)
			pending := make([]externalGameBrief, len(games))
			for i := range games {
				pending[i] = reviewBriefOf(&games[i])
			}
			return nil, syncReviewOutput{PendingReview: pending, Total: len(pending)}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_run", Description: "Trigger a sync for a storefront. Enqueues an async job and returns its id; does not block."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncRunInput) (*mcp.CallToolResult, syncJobOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncJobOutput{}, toolError("sync_run", err)
			}
			res, err := c.TriggerSync(ctx, key, sf)
			if err != nil {
				return nil, syncJobOutput{}, toolError("sync_run", err)
			}
			return nil, syncJobOutput{JobID: res.JobID, Storefront: res.Storefront, Status: res.Status, Message: res.Message}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_resolve", Description: "Match an external game to an IGDB id: an Unmatched one, or a matched one to correct it. Writes it and its other editions to the library at once; with only_this_edition, only the edition the ref names, which takes two same-title games apart (rematching it back onto the others' match puts them together again). Refused while a sync is still working on the game; retry once the sync is done. Ambiguous refs return the matching external games (with only_this_edition: their editions, each with its game's title) in `matches` — call again with an id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncResolveInput) (*mcp.CallToolResult, syncMatchOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncMatchOutput{}, toolError("sync_resolve", err)
			}
			id, title, matches, msg, err := mcpResolveExternalRef(ctx, c, key, sf, in.Ref, in.OnlyThisEdition)
			if err != nil {
				return nil, syncMatchOutput{}, toolError("sync_resolve", err)
			}
			if msg != "" {
				return nil, syncMatchOutput{Matches: matches, Message: msg}, nil
			}
			if err := c.MatchExternalGame(ctx, key, id, in.IgdbID, in.OrphanAction, in.OnlyThisEdition); err != nil {
				return nil, syncMatchOutput{}, toolError("sync_resolve", err)
			}
			return nil, syncMatchOutput{Message: fmt.Sprintf("resolved %q to IGDB id %d", title, in.IgdbID)}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_skip", Description: "Skip an external game and its other editions: later syncs leave them as they are, and a running sync's items of them end; the library is not changed. With only_this_edition, skip only the edition the ref names (e.g. one platform of a package). Ambiguous refs return the matching external games (with only_this_edition: their editions, each with its game's title) in `matches` — call again with an id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncSkipInput) (*mcp.CallToolResult, syncMatchOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncMatchOutput{}, toolError("sync_skip", err)
			}
			id, title, matches, msg, err := mcpResolveExternalRef(ctx, c, key, sf, in.Ref, in.OnlyThisEdition)
			if err != nil {
				return nil, syncMatchOutput{}, toolError("sync_skip", err)
			}
			if msg != "" {
				return nil, syncMatchOutput{Matches: matches, Message: msg}, nil
			}
			if err := c.SkipExternalGame(ctx, key, id, in.OnlyThisEdition); err != nil {
				return nil, syncMatchOutput{}, toolError("sync_skip", err)
			}
			return nil, syncMatchOutput{Message: fmt.Sprintf("skipped %q", title)}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_retry", Description: "Retry failed external-game matches for a storefront."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncStorefrontInput) (*mcp.CallToolResult, syncAckOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncAckOutput{}, toolError("sync_retry", err)
			}
			if err := c.RetryFailedExternalGames(ctx, key, sf); err != nil {
				return nil, syncAckOutput{}, toolError("sync_retry", err)
			}
			return nil, syncAckOutput{Storefront: sf, Message: "retrying failed external-game matches"}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_reset", Description: "Reset (clear) sync data for a storefront. Destructive — call explicitly."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncStorefrontInput) (*mcp.CallToolResult, syncAckOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncAckOutput{}, toolError("sync_reset", err)
			}
			if err := c.ResetSyncData(ctx, key, sf); err != nil {
				return nil, syncAckOutput{}, toolError("sync_reset", err)
			}
			return nil, syncAckOutput{Storefront: sf, Message: "sync data reset"}, nil
		})

	addTool(s, &mcp.Tool{Name: "sync_disconnect", Description: "Disconnect a storefront (remove its stored credentials)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in syncStorefrontInput) (*mcp.CallToolResult, syncAckOutput, error) {
			key := apiKey(ctx)
			sf, err := clientops.ResolveStorefront(ctx, c, key, in.Storefront)
			if err != nil {
				return nil, syncAckOutput{}, toolError("sync_disconnect", err)
			}
			if err := c.DisconnectStorefront(ctx, key, sf); err != nil {
				return nil, syncAckOutput{}, toolError("sync_disconnect", err)
			}
			return nil, syncAckOutput{Storefront: sf, Message: "storefront disconnected"}, nil
		})
}
