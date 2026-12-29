package mcptools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
)

// --- input schemas ---

type smellsDetailInput struct {
	CheckID string `json:"check_id" jsonschema:"check id (from library_smells_list)"`
	Page    int    `json:"page,omitempty" jsonschema:"page number (1-based)"`
	PerPage int    `json:"per_page,omitempty" jsonschema:"page size, max 200"`
}

type smellsRefsInput struct {
	CheckID string   `json:"check_id" jsonschema:"check id (from library_smells_list)"`
	Refs    []string `json:"refs" jsonschema:"game ids (UUID) or title substrings; for apply, pass an empty array [] to fix every flagged game"`
}

// --- output projections ---

type smellsListOutput struct {
	Checks []cliclient.SmellSummaryItem `json:"checks"`
}

type smellsDetailOutput struct {
	Items []cliclient.FlaggedItem `json:"items"`
	Total int                     `json:"total"`
	Page  int                     `json:"page"`
	Pages int                     `json:"pages"`
}

type smellsApplyOutput struct {
	Applied int         `json:"applied,omitempty"`
	Skipped int         `json:"skipped,omitempty"`
	Matches []gameBrief `json:"matches,omitempty"`
	Message string      `json:"message,omitempty"`
}

type smellsMutateOutput struct {
	Ignored  int         `json:"ignored,omitempty"`
	Restored int         `json:"restored,omitempty"`
	Matches  []gameBrief `json:"matches,omitempty"`
	Message  string      `json:"message,omitempty"`
}

type smellsIgnoredOutput struct {
	Items []cliclient.IgnoredItem `json:"items"`
	Total int                     `json:"total"`
	Page  int                     `json:"page"`
	Pages int                     `json:"pages"`
}

func registerDoctorTools(s *toolSet, c *cliclient.Client, apiKey KeyFunc) {
	addTool(s, &mcp.Tool{Name: "library_smells_list", Description: "List every library-health check with its tier (\"inconsistency\", or \"nudge\" for the Smell tier), whether it is auto-fixable, and how many games it currently flags."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, smellsListOutput, error) {
			key := apiKey(ctx)
			checks, err := c.ListSmells(ctx, key)
			if err != nil {
				return nil, smellsListOutput{}, toolError("library_smells_list", err)
			}
			return nil, smellsListOutput{Checks: checks}, nil
		})

	addTool(s, &mcp.Tool{Name: "library_smells_detail", Description: "List the flagged games for one check. suggested_status (the status Apply would set, auto-fix checks only) or detail says why each game is flagged. A check that flags storefront entries (store-disagrees-with-match) lists one item per entry, with external_game_id, its storefront and the store's game (store_igdb_id, store_igdb_title)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in smellsDetailInput) (*mcp.CallToolResult, smellsDetailOutput, error) {
			key := apiKey(ctx)
			res, err := c.ListSmellItems(ctx, key, in.CheckID, in.Page, in.PerPage)
			if err != nil {
				return nil, smellsDetailOutput{}, toolError("library_smells_detail", err)
			}
			return nil, smellsDetailOutput{Items: res.Items, Total: res.Total, Page: res.Page, Pages: res.Pages}, nil
		})

	addTool(s, &mcp.Tool{Name: "library_smells_apply", Description: "Apply an auto-fixable check's fix. With refs, fixes those games; with no refs, fixes every game the check flags. Ambiguous refs return the matching games in `matches` — call again with an id. Non-fixable checks return an error."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in smellsRefsInput) (*mcp.CallToolResult, smellsApplyOutput, error) {
			key := apiKey(ctx)
			var ids []string
			if len(in.Refs) == 0 {
				var err error
				ids, err = clientops.CollectFlaggedIDs(ctx, c, key, in.CheckID)
				if err != nil {
					return nil, smellsApplyOutput{}, toolError("library_smells_apply", err)
				}
				if len(ids) == 0 {
					return nil, smellsApplyOutput{Message: "no games flagged by this check"}, nil
				}
			} else {
				resolved, matches, msg, err := resolveGameIDs(ctx, c, key, in.Refs)
				if err != nil {
					return nil, smellsApplyOutput{}, toolError("library_smells_apply", err)
				}
				if msg != "" {
					return nil, smellsApplyOutput{Matches: matches, Message: msg}, nil
				}
				ids = resolved
			}
			res, err := clientops.ApplySmell(ctx, c, key, in.CheckID, ids)
			if err != nil {
				return nil, smellsApplyOutput{}, toolError("library_smells_apply", err)
			}
			return nil, smellsApplyOutput{Applied: res.Applied, Skipped: res.Skipped,
				Message: fmt.Sprintf("applied %d, skipped %d", res.Applied, res.Skipped)}, nil
		})

	addTool(s, &mcp.Tool{Name: "library_smells_ignore", Description: "Ignore flagged games for a check so they stop appearing; for a check that flags storefront entries, a game covers each of its flagged entries. Ambiguous refs return the matching games in `matches` — call again with an id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in smellsRefsInput) (*mcp.CallToolResult, smellsMutateOutput, error) {
			key := apiKey(ctx)
			ids, matches, msg, err := resolveGameIDs(ctx, c, key, in.Refs)
			if err != nil {
				return nil, smellsMutateOutput{}, toolError("library_smells_ignore", err)
			}
			if msg != "" {
				return nil, smellsMutateOutput{Matches: matches, Message: msg}, nil
			}
			n, err := clientops.IgnoreSmell(ctx, c, key, in.CheckID, ids)
			if err != nil {
				return nil, smellsMutateOutput{}, toolError("library_smells_ignore", err)
			}
			return nil, smellsMutateOutput{Ignored: n, Message: fmt.Sprintf("ignored %d game(s)", n)}, nil
		})

	addTool(s, &mcp.Tool{Name: "library_smells_restore", Description: "Restore ignored games for a check so it flags them again. Ambiguous refs return the matching games in `matches` — call again with an id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in smellsRefsInput) (*mcp.CallToolResult, smellsMutateOutput, error) {
			key := apiKey(ctx)
			ids, matches, msg, err := resolveGameIDs(ctx, c, key, in.Refs)
			if err != nil {
				return nil, smellsMutateOutput{}, toolError("library_smells_restore", err)
			}
			if msg != "" {
				return nil, smellsMutateOutput{Matches: matches, Message: msg}, nil
			}
			n, err := clientops.RestoreSmell(ctx, c, key, in.CheckID, ids)
			if err != nil {
				return nil, smellsMutateOutput{}, toolError("library_smells_restore", err)
			}
			return nil, smellsMutateOutput{Restored: n, Message: fmt.Sprintf("restored %d game(s)", n)}, nil
		})

	addTool(s, &mcp.Tool{Name: "library_smells_ignored", Description: "List the games currently ignored for one check."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in smellsDetailInput) (*mcp.CallToolResult, smellsIgnoredOutput, error) {
			key := apiKey(ctx)
			res, err := c.ListIgnoredSmells(ctx, key, in.CheckID, in.Page, in.PerPage)
			if err != nil {
				return nil, smellsIgnoredOutput{}, toolError("library_smells_ignored", err)
			}
			return nil, smellsIgnoredOutput{Items: res.Items, Total: res.Total, Page: res.Page, Pages: res.Pages}, nil
		})
}
