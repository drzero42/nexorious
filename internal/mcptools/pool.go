package mcptools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
)

type poolListOutput struct {
	Pools []cliclient.PoolListItem `json:"pools"`
}

type poolShowInput struct {
	Ref string `json:"ref" jsonschema:"pool id (UUID) or name"`
}

type poolShowOutput struct {
	Pool    *cliclient.PoolDetail    `json:"pool,omitempty"`
	Matches []cliclient.PoolListItem `json:"matches,omitempty"`
	Message string                   `json:"message,omitempty"`
}

// poolWriteOutput is the standard output for pool write tools.
type poolWriteOutput struct {
	Pool    *cliclient.PoolListItem  `json:"pool,omitempty"`
	Pools   []cliclient.PoolListItem `json:"pools,omitempty"`
	Matches []cliclient.PoolListItem `json:"matches,omitempty"`
	Message string                   `json:"message,omitempty"`
}

// poolGamesOutput is the output for pool membership tools.
type poolGamesOutput struct {
	Pool        *cliclient.PoolListItem  `json:"pool,omitempty"`
	Matches     []cliclient.PoolListItem `json:"matches,omitempty"`
	GameMatches []gameBrief              `json:"game_matches,omitempty"`
	Count       int64                    `json:"count,omitempty"`
	Message     string                   `json:"message,omitempty"`
}

// poolFilter is a pool's saved filter as an MCP input. It must be a map, not
// json.RawMessage: the SDK infers a []byte as null|array and rejects the
// object agents send (#1293). The server validates the contents.
type poolFilter map[string]any

// poolCreateInput is the input schema for pool_create.
type poolCreateInput struct {
	Name   string     `json:"name" jsonschema:"pool name"`
	Color  *string    `json:"color,omitempty" jsonschema:"hex color e.g. #6B7280"`
	Filter poolFilter `json:"filter,omitempty" jsonschema:"saved filter object e.g. {\"filters\":[{\"genre\":[\"RPG\"]}]}"`
}

// poolEditInput is the input schema for pool_edit.
type poolEditInput struct {
	Ref         string     `json:"ref" jsonschema:"pool id (UUID) or name"`
	Name        *string    `json:"name,omitempty" jsonschema:"new pool name"`
	Color       *string    `json:"color,omitempty" jsonschema:"new hex color"`
	Filter      poolFilter `json:"filter,omitempty" jsonschema:"new saved filter object e.g. {\"filters\":[{\"genre\":[\"RPG\"]}]}"`
	ClearFilter bool       `json:"clear_filter,omitempty" jsonschema:"set true to remove the saved filter"`
}

// poolRmInput is the input schema for pool_rm.
type poolRmInput struct {
	Ref string `json:"ref" jsonschema:"pool id (UUID) or name"`
}

// poolAddInput is the input schema for pool_add.
type poolAddInput struct {
	Pool  string   `json:"pool" jsonschema:"pool id (UUID) or name"`
	Games []string `json:"games" jsonschema:"one or more game ids (UUID) or title substrings"`
}

// poolRemoveInput is the input schema for pool_remove.
type poolRemoveInput struct {
	Pool  string   `json:"pool" jsonschema:"pool id (UUID) or name"`
	Games []string `json:"games" jsonschema:"one or more game ids (UUID) or title substrings"`
}

// poolQueueInput is the input schema for pool_queue.
type poolQueueInput struct {
	Pool  string   `json:"pool" jsonschema:"pool id (UUID) or name"`
	Games []string `json:"games" jsonschema:"ordered list of game ids (UUID) or title substrings for the queue"`
}

// poolReorderInput is the input schema for pool_reorder.
type poolReorderInput struct {
	Pools []string `json:"pools" jsonschema:"pool ids (UUID) or names in desired order"`
}

// resolvePoolRef resolves a single pool from ref. A ref that matches several
// pools gives a nil pool, the matches and a message for the agent (no
// mutation); one that matches none is a tool error.
func resolvePoolRef(ctx context.Context, c *cliclient.Client, key, ref, tool string) (pool *cliclient.PoolListItem, matches []cliclient.PoolListItem, msg string, err error) {
	pools, err := clientops.FindPoolsByRef(ctx, c, key, ref)
	if err != nil {
		return nil, nil, "", toolError(tool, err)
	}
	switch len(pools) {
	case 0:
		return nil, nil, "", fmt.Errorf("%s: no pool matching %q", tool, ref)
	case 1:
		return &pools[0], nil, "", nil
	}
	return nil, pools, fmt.Sprintf("%q matches %d pools; call again with one of these ids", ref, len(pools)), nil
}

// freshPools re-reads the pool list after a successful mutation and returns
// each id's pool as it is now, in the given order. Only the list endpoint
// carries position/queue_count/candidate_count, so the pool resolved before
// the mutation (or the Pool a write returns) is out of date.
func freshPools(ctx context.Context, c *cliclient.Client, key, tool string, ids ...string) ([]cliclient.PoolListItem, error) {
	pools, err := c.ListPools(ctx, key)
	if err != nil {
		return nil, toolError(tool+" (change applied; re-reading the pool failed)", err)
	}
	byID := make(map[string]cliclient.PoolListItem, len(pools))
	for _, p := range pools {
		byID[p.ID] = p
	}
	out := make([]cliclient.PoolListItem, 0, len(ids))
	for _, id := range ids {
		p, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%s: change applied, but pool %s is missing when re-reading the pool list", tool, id)
		}
		out = append(out, p)
	}
	return out, nil
}

// freshPool is freshPools for a single pool.
func freshPool(ctx context.Context, c *cliclient.Client, key, tool, id string) (*cliclient.PoolListItem, error) {
	pools, err := freshPools(ctx, c, key, tool, id)
	if err != nil {
		return nil, err
	}
	return &pools[0], nil
}

func registerPoolTools(s *toolSet, c *cliclient.Client, apiKey KeyFunc) {
	addTool(s, &mcp.Tool{Name: "pool_list", Description: "List all play-planning pools with queue and candidate counts."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, poolListOutput, error) {
			key := apiKey(ctx)
			pools, err := c.ListPools(ctx, key)
			if err != nil {
				return nil, poolListOutput{}, toolError("pool_list", err)
			}
			return nil, poolListOutput{Pools: pools}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_show", Description: "Show a pool's full detail including its ordered queue and candidates. If the name matches multiple pools, returns the matching pools in `matches` to choose from."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolShowInput) (*mcp.CallToolResult, poolShowOutput, error) {
			key := apiKey(ctx)
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Ref, "pool_show")
			if pool == nil {
				return nil, poolShowOutput{Matches: matches, Message: msg}, err
			}
			detail, err := c.GetPool(ctx, key, pool.ID)
			if err != nil {
				return nil, poolShowOutput{}, toolError("pool_show", err)
			}
			return nil, poolShowOutput{Pool: detail}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_create", Description: "Create a new play-planning pool."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolCreateInput) (*mcp.CallToolResult, poolWriteOutput, error) {
			key := apiKey(ctx)
			var filter json.RawMessage
			if len(in.Filter) > 0 {
				b, err := json.Marshal(in.Filter)
				if err != nil {
					return nil, poolWriteOutput{}, fmt.Errorf("pool_create: encode filter: %w", err)
				}
				filter = b
			}
			pool, err := c.CreatePool(ctx, key, in.Name, in.Color, filter)
			if err != nil {
				return nil, poolWriteOutput{}, toolError("pool_create", err)
			}
			fresh, err := freshPool(ctx, c, key, "pool_create", pool.ID)
			if err != nil {
				return nil, poolWriteOutput{}, err
			}
			return nil, poolWriteOutput{Pool: fresh, Message: fmt.Sprintf("Created pool %q (%s).", pool.Name, pool.ID)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_edit", Description: "Edit a pool's name, color, or saved filter. Ambiguous names return the matching pools in `matches` — call again with the id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolEditInput) (*mcp.CallToolResult, poolWriteOutput, error) {
			key := apiKey(ctx)
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Ref, "pool_edit")
			if pool == nil {
				return nil, poolWriteOutput{Matches: matches, Message: msg}, err
			}
			fields := map[string]any{}
			if in.Name != nil {
				fields["name"] = *in.Name
			}
			if in.Color != nil {
				fields["color"] = *in.Color
			}
			if in.ClearFilter {
				fields["filter"] = nil
			} else if len(in.Filter) > 0 {
				fields["filter"] = in.Filter
			}
			if len(fields) == 0 {
				return nil, poolWriteOutput{}, fmt.Errorf("pool_edit: nothing to change; provide name, color, filter, or clear_filter")
			}
			updated, err := c.UpdatePool(ctx, key, pool.ID, fields)
			if err != nil {
				return nil, poolWriteOutput{}, toolError("pool_edit", err)
			}
			fresh, err := freshPool(ctx, c, key, "pool_edit", updated.ID)
			if err != nil {
				return nil, poolWriteOutput{}, err
			}
			return nil, poolWriteOutput{Pool: fresh, Message: fmt.Sprintf("Updated pool %q.", updated.Name)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_rm", Description: "Delete a pool. Ambiguous names return the matching pools in `matches` — call again with the id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolRmInput) (*mcp.CallToolResult, poolWriteOutput, error) {
			key := apiKey(ctx)
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Ref, "pool_rm")
			if pool == nil {
				return nil, poolWriteOutput{Matches: matches, Message: msg}, err
			}
			if err := c.DeletePool(ctx, key, pool.ID); err != nil {
				return nil, poolWriteOutput{}, toolError("pool_rm", err)
			}
			return nil, poolWriteOutput{Message: fmt.Sprintf("Deleted pool %q (%s).", pool.Name, pool.ID)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_add", Description: "Add games to a pool as candidates. Ambiguous pool refs return the matching pools in `matches`, and ambiguous game refs the matching games in `game_matches` — call again with ids."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolAddInput) (*mcp.CallToolResult, poolGamesOutput, error) {
			key := apiKey(ctx)
			if len(in.Games) == 0 {
				return nil, poolGamesOutput{}, fmt.Errorf("pool_add: provide at least one game")
			}
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Pool, "pool_add")
			if pool == nil {
				return nil, poolGamesOutput{Matches: matches, Message: msg}, err
			}
			ids, gameMatches, msg, err := resolveGameIDs(ctx, c, key, in.Games)
			if err != nil {
				return nil, poolGamesOutput{}, toolError("pool_add", err)
			}
			if msg != "" {
				return nil, poolGamesOutput{Pool: pool, GameMatches: gameMatches, Message: msg}, nil
			}
			var n int64 = 1
			if len(ids) == 1 {
				if err := c.AddPoolGame(ctx, key, pool.ID, ids[0]); err != nil {
					return nil, poolGamesOutput{}, toolError("pool_add", err)
				}
			} else {
				if n, err = c.BulkAddPoolGames(ctx, key, pool.ID, ids); err != nil {
					return nil, poolGamesOutput{}, toolError("pool_add", err)
				}
			}
			fresh, err := freshPool(ctx, c, key, "pool_add", pool.ID)
			if err != nil {
				return nil, poolGamesOutput{}, err
			}
			return nil, poolGamesOutput{Pool: fresh, Count: n, Message: fmt.Sprintf("Added %d game(s) to %q.", n, pool.Name)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_remove", Description: "Remove games from a pool. Ambiguous pool refs return the matching pools in `matches`, and ambiguous game refs the matching games in `game_matches` — call again with ids."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolRemoveInput) (*mcp.CallToolResult, poolGamesOutput, error) {
			key := apiKey(ctx)
			if len(in.Games) == 0 {
				return nil, poolGamesOutput{}, fmt.Errorf("pool_remove: provide at least one game")
			}
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Pool, "pool_remove")
			if pool == nil {
				return nil, poolGamesOutput{Matches: matches, Message: msg}, err
			}
			ids, gameMatches, msg, err := resolveGameIDs(ctx, c, key, in.Games)
			if err != nil {
				return nil, poolGamesOutput{}, toolError("pool_remove", err)
			}
			if msg != "" {
				return nil, poolGamesOutput{Pool: pool, GameMatches: gameMatches, Message: msg}, nil
			}
			for _, id := range ids {
				if err := c.RemovePoolGame(ctx, key, pool.ID, id); err != nil {
					return nil, poolGamesOutput{}, toolError(fmt.Sprintf("pool_remove %s", id), err)
				}
			}
			fresh, err := freshPool(ctx, c, key, "pool_remove", pool.ID)
			if err != nil {
				return nil, poolGamesOutput{}, err
			}
			return nil, poolGamesOutput{Pool: fresh, Count: int64(len(ids)), Message: fmt.Sprintf("Removed %d game(s) from %q.", len(ids), pool.Name)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_queue", Description: "Set a pool's ordered queue (declarative — BulkAdd then SetQueue). Ambiguous pool refs return the matching pools in `matches`, and ambiguous game refs the matching games in `game_matches` — call again with ids."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolQueueInput) (*mcp.CallToolResult, poolGamesOutput, error) {
			key := apiKey(ctx)
			pool, matches, msg, err := resolvePoolRef(ctx, c, key, in.Pool, "pool_queue")
			if pool == nil {
				return nil, poolGamesOutput{Matches: matches, Message: msg}, err
			}
			ids, gameMatches, msg, err := resolveGameIDs(ctx, c, key, in.Games)
			if err != nil {
				return nil, poolGamesOutput{}, toolError("pool_queue", err)
			}
			if msg != "" {
				return nil, poolGamesOutput{Pool: pool, GameMatches: gameMatches, Message: msg}, nil
			}
			if len(ids) > 0 {
				if _, err := c.BulkAddPoolGames(ctx, key, pool.ID, ids); err != nil {
					return nil, poolGamesOutput{}, toolError("pool_queue (bulk-add)", err)
				}
			}
			if err := c.SetQueue(ctx, key, pool.ID, ids); err != nil {
				return nil, poolGamesOutput{}, toolError("pool_queue (set-queue)", err)
			}
			fresh, err := freshPool(ctx, c, key, "pool_queue", pool.ID)
			if err != nil {
				return nil, poolGamesOutput{}, err
			}
			if len(ids) == 0 {
				return nil, poolGamesOutput{Pool: fresh, Message: fmt.Sprintf("Cleared the queue for %q.", pool.Name)}, nil
			}
			return nil, poolGamesOutput{Pool: fresh, Count: int64(len(ids)), Message: fmt.Sprintf("Queued %d game(s) in %q.", len(ids), pool.Name)}, nil
		})

	addTool(s, &mcp.Tool{Name: "pool_reorder", Description: "Reorder pools — positions follow argument order. Ambiguous pool refs return the matching pools in `matches` — call again with ids."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in poolReorderInput) (*mcp.CallToolResult, poolWriteOutput, error) {
			key := apiKey(ctx)
			if len(in.Pools) == 0 {
				return nil, poolWriteOutput{}, fmt.Errorf("pool_reorder: provide at least one pool")
			}
			var ids []string
			for _, ref := range in.Pools {
				pool, matches, msg, err := resolvePoolRef(ctx, c, key, ref, "pool_reorder")
				if pool == nil {
					return nil, poolWriteOutput{Matches: matches, Message: msg}, err
				}
				ids = append(ids, pool.ID)
			}
			if err := c.ReorderPools(ctx, key, ids); err != nil {
				return nil, poolWriteOutput{}, toolError("pool_reorder", err)
			}
			fresh, err := freshPools(ctx, c, key, "pool_reorder", ids...)
			if err != nil {
				return nil, poolWriteOutput{}, err
			}
			return nil, poolWriteOutput{Pools: fresh, Message: fmt.Sprintf("Reordered %d pool(s).", len(ids))}, nil
		})
}
