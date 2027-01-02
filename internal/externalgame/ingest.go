package externalgame

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/usergame"
)

// Sighting is one game as a storefront listed it at a sync.
type Sighting struct {
	UserID     string
	Storefront string
	ExternalID string
	Title      string
	// OwnershipStatus is owned when empty: a storefront sets it only when it
	// lists the game as something else (e.g. a subscription).
	OwnershipStatus enum.OwnershipStatus
	// SourceMetadata is kept as stored when empty.
	SourceMetadata map[string]string
	// StoreLink is the store link the storefront's library names (itch.io's
	// page URL); the stored one is kept when it is empty.
	StoreLink string
	// IGDBStoreID is the ID IGDB keeps for the product, empty for a
	// storefront without one or a sync that found none (an Epic catalog
	// lookup that failed). An empty one keeps the stored ID; a changed ID
	// clears the stored lookup result.
	IGDBStoreID string
	// Platforms are canonical platform slugs, already resolved by the caller.
	// PlaytimeHours and the achievements go on the first one.
	Platforms     []string
	PlaytimeHours float64
	// PlatformPlaytimeHours, when not nil, gives each platform its own hours
	// in place of PlaytimeHours; a platform missing from it gets 0.
	PlatformPlaytimeHours map[string]float64
	AchievementsUnlocked  *int
	AchievementsTotal     *int
}

// Seen writes a game a sync fetched, and its platform rows, and returns its
// id and whether it is skipped. A game that is new here is not given a
// decision: its match worker takes a same-title game's decision (precedent) or
// searches. A known game keeps its match and skip and is available again.
func Seen(ctx context.Context, db bun.IDB, s Sighting) (id string, skipped bool, err error) {
	if s.OwnershipStatus == "" {
		s.OwnershipStatus = enum.OwnershipOwned
	}
	var row struct {
		ID        string `bun:"id"`
		IsSkipped bool   `bun:"is_skipped"`
	}
	var sourceMetaJSON []byte
	if len(s.SourceMetadata) > 0 {
		sourceMetaJSON, _ = json.Marshal(s.SourceMetadata) //nolint:errcheck // marshaling a map[string]string cannot fail
	}
	if err := db.NewRaw(`
		INSERT INTO external_games (id, user_id, storefront, external_id, title, is_available, ownership_status, source_metadata, store_link, igdb_store_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, true, ?, ?, NULLIF(?, ''), NULLIF(?, ''), now(), now())
		ON CONFLICT (user_id, storefront, external_id) DO UPDATE SET
			title = EXCLUDED.title,
			igdb_store_id = COALESCE(EXCLUDED.igdb_store_id, external_games.igdb_store_id),
			`+clearStaleStoreIDResult+`
			ownership_status = EXCLUDED.ownership_status,
			source_metadata = COALESCE(EXCLUDED.source_metadata, external_games.source_metadata),
			store_link = COALESCE(EXCLUDED.store_link, external_games.store_link),
			is_available = true,
			updated_at = now()
		RETURNING id, is_skipped`,
		uuid.NewString(), s.UserID, s.Storefront, s.ExternalID, s.Title,
		s.OwnershipStatus, nullableJSON(sourceMetaJSON), s.StoreLink, s.IGDBStoreID,
	).Scan(ctx, &row); err != nil {
		return "", false, fmt.Errorf("upsert external_game: %w", err)
	}
	if err := upsertPlatforms(ctx, db, row.ID, s); err != nil {
		return "", false, err
	}
	return row.ID, row.IsSkipped, nil
}

// nullableJSON returns nil when b is empty so the column is written as SQL NULL.
// When non-empty it returns a json.RawMessage so pgdriver encodes it as JSONB.
func nullableJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

func upsertPlatforms(ctx context.Context, db bun.IDB, id string, s Sighting) error {
	for i, platform := range s.Platforms {
		hours := 0.0
		var unlocked, total *int
		if s.PlatformPlaytimeHours != nil {
			hours = s.PlatformPlaytimeHours[platform]
		} else if i == 0 {
			hours = s.PlaytimeHours
		}
		if i == 0 {
			unlocked = s.AchievementsUnlocked
			total = s.AchievementsTotal
		}
		if _, err := db.NewRaw(`
			INSERT INTO external_game_platforms (id, external_game_id, platform, hours_played, achievements_unlocked, achievements_total, created_at)
			VALUES (?, ?, ?, ?, ?, ?, now())
			ON CONFLICT (external_game_id, platform) DO UPDATE SET
				hours_played = GREATEST(EXCLUDED.hours_played, external_game_platforms.hours_played),
				achievements_unlocked = COALESCE(EXCLUDED.achievements_unlocked, external_game_platforms.achievements_unlocked),
				achievements_total = COALESCE(EXCLUDED.achievements_total, external_game_platforms.achievements_total)`,
			uuid.NewString(), id, platform, hours, unlocked, total,
		).Exec(ctx); err != nil {
			return fmt.Errorf("upsert platform %s: %w", platform, err)
		}
	}
	return nil
}

// PrunePlatforms deletes the platform rows of the External game id whose
// platform is not in keep: the platforms a sync no longer lists for it.
func PrunePlatforms(ctx context.Context, db bun.IDB, id string, keep []string) error {
	_, err := db.NewRaw(`
		DELETE FROM external_game_platforms
		WHERE external_game_id = ? AND platform NOT IN (?)`,
		id, bun.List(keep),
	).Exec(ctx)
	return err
}

// MarkUnavailable marks the External game id unavailable: the storefront no
// longer lists it. It reports whether it changed the row, so a caller writes
// its 'removed' row once.
//
// A game that leaves takes its subscription Copies to no_longer_owned, on each
// platform no game the storefront still lists gives a higher ownership
// (siblingOwnership):
// the account cannot play them any more. Run it inside a transaction, so the
// game and its Copies change together.
func MarkUnavailable(ctx context.Context, db bun.IDB, id string) (bool, error) {
	var eg models.ExternalGame
	err := db.NewRaw(
		`UPDATE external_games SET is_available = false, updated_at = now() WHERE id = ? AND is_available = true RETURNING *`, id,
	).Scan(ctx, &eg)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mark game unavailable: %w", err)
	}
	// An unmatched or skipped game has written no Copy.
	if eg.ResolvedIGDBID == nil || eg.IsSkipped {
		return true, nil
	}
	siblings, err := siblingOwnership(ctx, db, eg)
	if err != nil {
		return false, err
	}
	var platforms []string
	if err := db.NewRaw(
		`SELECT platform FROM external_game_platforms WHERE external_game_id = ?`, eg.ID,
	).Scan(ctx, &platforms); err != nil {
		return false, fmt.Errorf("load platforms of removed game: %w", err)
	}
	// A listed game that is itself no longer owned (a lapsed subscription
	// title) does not keep the Copy a subscription.
	platforms = slices.DeleteFunc(platforms, func(p string) bool {
		return siblings[p].Rank() > enum.OwnershipNoLongerOwned.Rank()
	})
	if err := usergame.LowerLostSubscription(ctx, db, eg.UserID, *eg.ResolvedIGDBID, eg.Storefront, platforms); err != nil {
		return false, err
	}
	return true, nil
}

// AutoMatch is the write of a confident match found by the match worker's
// search: the External game id takes a same-title game's decision made during
// the search if there is one (precedent first), otherwise the search's match
// igdbID. It reports whether it wrote igdbID. The write is guarded so a
// Match or Skip that committed during the search wins (#1338). A games row
// it creates takes igdbTitle, the IGDB title, not the storefront's (#1455);
// storefrontTitle is the title the caller read before the search.
func AutoMatch(ctx context.Context, db bun.IDB, id, storefrontTitle string, igdbID int32, igdbTitle string) (bool, error) {
	took, err := TakePrecedent(ctx, db, id)
	if err != nil || took {
		return false, err
	}
	return matchUndecided(ctx, db, id, igdbID, cmp.Or(igdbTitle, storefrontTitle))
}

// matchUndecided matches the External game id to igdbID, creating its games
// row titled igdbTitle, unless the game has a decision. It reports whether it
// wrote igdbID.
func matchUndecided(ctx context.Context, db bun.IDB, id string, igdbID int32, igdbTitle string) (bool, error) {
	if err := igdbgame.EnsureStub(ctx, db, igdbID, igdbTitle); err != nil {
		return false, err
	}
	res, err := db.NewRaw(
		`UPDATE external_games eg SET resolved_igdb_id = ?, failed_at = NULL, updated_at = now() WHERE eg.id = ? AND `+Undecided("eg"),
		igdbID, id,
	).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("match external_game: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("match external_game: rows affected: %w", err)
	}
	return n > 0, nil
}

// AutoSkip is the sync's own Skip (#2100): the External game id, which its
// storefront's name marks as not a game and which the match worker's search
// found no match for, is skipped as the user's Skip would skip it alone. It
// is skipped only when it has no decision, the user has not unskipped it
// (skip_cleared) and no same-title game has a decision it would take
// (precedent). It reports whether it skipped the game; when it did not, the
// caller leaves the game Unmatched, which takes a precedent or a Match made
// meanwhile.
func AutoSkip(ctx context.Context, db bun.IDB, id string) (bool, error) {
	res, err := db.NewRaw(
		`UPDATE external_games e SET is_skipped = true, failed_at = NULL, updated_at = now()
		 WHERE e.id = ? AND NOT e.skip_cleared AND `+Undecided("e")+`
		   AND NOT EXISTS (SELECT 1 `+precedentFrom+`)`,
		id, id,
	).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("skip external_game: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("skip external_game: rows affected: %w", err)
	}
	return n > 0, nil
}

// MatchDLC is the write of the IGDB DLC an Owned extra was found to be
// (internal/dlcimport, #2076): the External game id is matched to igdbID unless
// the user decided it. Unlike AutoMatch it takes no same-title game's decision:
// two games' extras often share a title ("Season Pass", a character pack), and
// the DLC was already chosen from its own parent's list. It reports whether
// it wrote igdbID.
func MatchDLC(ctx context.Context, db bun.IDB, id string, igdbID int32, igdbTitle string) (bool, error) {
	return matchUndecided(ctx, db, id, igdbID, igdbTitle)
}

// MatchUnderLock reads the match of the External game id and share-locks its
// row, so a Match in progress is waited for (#1338). A missing row is not an
// error: it has no match (nil).
func MatchUnderLock(ctx context.Context, tx bun.Tx, id string) (*int32, error) {
	var resolved *int32
	if err := tx.NewRaw(
		`SELECT resolved_igdb_id FROM external_games WHERE id = ? FOR SHARE`, id,
	).Scan(ctx, &resolved); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("lock external game: %w", err)
	}
	return resolved, nil
}
