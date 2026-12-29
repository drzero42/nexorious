package filter

import (
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/dbutil"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/notehtml"
)

const joinUserGamePlatforms = "LEFT JOIN user_game_platforms AS ugp ON ugp.user_game_id = ug.id"

const joinGames = "LEFT JOIN games AS g ON g.id = ug.game_id"

// ApplyPlayStatus filters by user_games.play_status. Multiple statuses OR
// together (a game matches if its status is in the selected set), mirroring the
// other multi-value enum facets.
func ApplyPlayStatus(fb *FilterBuilder, statuses []string) {
	if len(statuses) == 0 {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.play_status IN (?)", bun.List(statuses))
	})
}

// The kinds ApplyKind takes: games that are not DLC, or only DLC.
const (
	KindGame = "game"
	KindDLC  = "dlc"
)

// ApplyKind keeps the games (KindGame) or the DLC (KindDLC), by the game's
// IGDB game type (enum.DLCGameTypes). A game with no type yet counts as a
// game. Any other kind, the empty one included, keeps both.
func ApplyKind(fb *FilterBuilder, kind string) {
	if kind != KindGame && kind != KindDLC {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		if kind == KindDLC {
			return q.Where("g.igdb_game_type IN (?)", bun.List(enum.DLCGameTypes))
		}
		return q.Where("(g.igdb_game_type IS NULL OR g.igdb_game_type NOT IN (?))", bun.List(enum.DLCGameTypes))
	})
}

// ApplyOwnershipStatus filters by user_game_platforms.ownership_status.
func ApplyOwnershipStatus(fb *FilterBuilder, status string) {
	if status == "" {
		return
	}
	fb.AddJoin("ugp", joinUserGamePlatforms)
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ugp.ownership_status = ?", status)
	})
}

// ApplyIsLoved filters by user_games.is_loved.
func ApplyIsLoved(fb *FilterBuilder, v *bool) {
	if v == nil {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.is_loved = ?", *v)
	})
}

// ApplyRatingMin filters by user_games.personal_rating >= min.
func ApplyRatingMin(fb *FilterBuilder, min *float64) {
	if min == nil {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.personal_rating >= ?", *min)
	})
}

// ApplyRatingMax filters by user_games.personal_rating <= max.
func ApplyRatingMax(fb *FilterBuilder, max *float64) {
	if max == nil {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.personal_rating <= ?", *max)
	})
}

// ApplyTimeToBeat filters by games.howlongtobeat_main within [min, max].
// A NULL howlongtobeat_main never matches a range (NULL comparisons are false).
// Requires the games JOIN, like the genre/theme facets.
func ApplyTimeToBeat(fb *FilterBuilder, min, max *float64) {
	if min == nil && max == nil {
		return
	}
	fb.AddGamesJoin()
	if min != nil {
		fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("g.howlongtobeat_main >= ?", *min)
		})
	}
	if max != nil {
		fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("g.howlongtobeat_main <= ?", *max)
		})
	}
}

// ApplyHasNotes filters by whether personal_notes is present.
func ApplyHasNotes(fb *FilterBuilder, v *bool) {
	if v == nil {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		if *v {
			return q.Where("ug.personal_notes IS NOT NULL AND ug.personal_notes != ''")
		}
		return q.Where("ug.personal_notes IS NULL OR ug.personal_notes = ''")
	})
}

// ApplyPlatform filters by platform name(s). "unknown" maps to NULL.
func ApplyPlatform(fb *FilterBuilder, platforms []string) {
	if len(platforms) == 0 {
		return
	}
	fb.AddJoin("ugp", joinUserGamePlatforms)

	hasUnknown := false
	known := make([]string, 0, len(platforms))
	for _, p := range platforms {
		if p == "unknown" {
			hasUnknown = true
		} else {
			known = append(known, p)
		}
	}

	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			if len(known) > 0 {
				q = q.WhereOr("ugp.platform IN (?)", bun.List(known))
			}
			if hasUnknown {
				q = q.WhereOr("ugp.platform IS NULL")
			}
			return q
		})
	})
}

// ApplyStorefront filters by storefront name(s). "unknown" maps to NULL.
func ApplyStorefront(fb *FilterBuilder, storefronts []string) {
	if len(storefronts) == 0 {
		return
	}
	fb.AddJoin("ugp", joinUserGamePlatforms)

	hasUnknown := false
	known := make([]string, 0, len(storefronts))
	for _, s := range storefronts {
		if s == "unknown" {
			hasUnknown = true
		} else {
			known = append(known, s)
		}
	}

	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			if len(known) > 0 {
				q = q.WhereOr("ugp.storefront IN (?)", bun.List(known))
			}
			if hasUnknown {
				q = q.WhereOr("ugp.storefront IS NULL")
			}
			return q
		})
	})
}

// ApplyGenre filters by game genre (ILIKE match).
func ApplyGenre(fb *FilterBuilder, genres []string) {
	if len(genres) == 0 {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			for _, g := range genres {
				q = q.WhereOr("g.genre ILIKE ?", dbutil.LikeContains(g))
			}
			return q
		})
	})
}

// ApplyGameMode filters by game mode (ILIKE match).
func ApplyGameMode(fb *FilterBuilder, modes []string) {
	if len(modes) == 0 {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			for _, m := range modes {
				q = q.WhereOr("g.game_modes ILIKE ?", dbutil.LikeContains(m))
			}
			return q
		})
	})
}

// ApplyTheme filters by theme (ILIKE match).
func ApplyTheme(fb *FilterBuilder, themes []string) {
	if len(themes) == 0 {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			for _, t := range themes {
				q = q.WhereOr("g.themes ILIKE ?", dbutil.LikeContains(t))
			}
			return q
		})
	})
}

// ApplyPlayerPerspective filters by player perspective (ILIKE match).
func ApplyPlayerPerspective(fb *FilterBuilder, perspectives []string) {
	if len(perspectives) == 0 {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			for _, p := range perspectives {
				q = q.WhereOr("g.player_perspectives ILIKE ?", dbutil.LikeContains(p))
			}
			return q
		})
	})
}

// ApplyTag filters by tag IDs via subquery.
func ApplyTag(fb *FilterBuilder, tagIDs []string) {
	if len(tagIDs) == 0 {
		return
	}
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.id IN (SELECT user_game_id FROM user_game_tags WHERE tag_id IN (?))", bun.List(tagIDs))
	})
}

// ApplyPool keeps the games in any of the pools poolIDs, or with
// notInAnyPool also the games in none of the owner's pools; the values OR
// together. Only the game owner's pools count, so another user's pool id
// matches nothing. It is a library facet only: a pool's saved filter
// (PoolFilter) never filters by pool.
func ApplyPool(fb *FilterBuilder, poolIDs []string, notInAnyPool bool) {
	if len(poolIDs) == 0 && !notInAnyPool {
		return
	}
	const member = `EXISTS (SELECT 1 FROM pool_games AS pg JOIN pools AS p ON p.id = pg.pool_id
		WHERE pg.user_game_id = ug.id AND p.user_id = ug.user_id`
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			if len(poolIDs) > 0 {
				q = q.WhereOr(member+` AND pg.pool_id IN (?))`, bun.List(poolIDs))
			}
			if notInAnyPool {
				q = q.WhereOr(`NOT ` + member + `)`)
			}
			return q
		})
	})
}

// ApplyWishlist filters user_games by wishlist state. With onlyWishlisted=true
// it returns only wishlisted entries; otherwise it excludes them (the default
// for the main library and bulk-selection ID lists).
func ApplyWishlist(fb *FilterBuilder, onlyWishlisted bool) {
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.is_wishlisted = ?", onlyWishlisted)
	})
}

// ApplySearch filters by title (TitleMatches) or by a phrase in the personal
// notes.
func ApplySearch(fb *FilterBuilder, query string) {
	if query == "" {
		return
	}
	fb.AddGamesJoin()
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return whereTitleOrNotesMatch(q, query)
	})
}

// whereTitleOrNotesMatch adds the condition that the game's title matches query
// (TitleMatches) or that the personal notes contain it as one phrase (ILIKE).
// Notes are HTML (internal/notehtml), which stores `&`, `<` and `>` escaped, so
// the notes are also matched against the query escaped the same way; the query
// as typed still finds a note stored as plain text before notes were cleaned.
func whereTitleOrNotesMatch(q *bun.SelectQuery, query string) *bun.SelectQuery {
	pattern := dbutil.LikeContains(query)
	escaped := dbutil.LikeContains(notehtml.EscapeText(query))
	title, args := TitleMatches("g.title", query)
	return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
		q = q.WhereOr(title, args...)
		q = q.WhereOr("ug.personal_notes IS NOT NULL AND (ug.personal_notes ILIKE ? OR ug.personal_notes ILIKE ?)", pattern, escaped)
		return q
	})
}
