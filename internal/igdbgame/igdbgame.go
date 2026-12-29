// Package igdbgame owns the games row of an IGDB game (ADR 0011): it is the
// only non-test code that inserts, updates or deletes a games row. The API,
// Import, the metadata refresh, the External game module and the scheduler
// call it. It imports none of internal/joblifecycle, internal/worker/tasks or
// internal/api. guard_test.go enforces both rules.
//
// Fetch asks IGDB and saves the cover; Insert and Write put what it fetched
// in the row, so the metadata refresh can write inside its item's
// transaction. EnsureWithMetadata is Import's path: it completes a missing
// row or a stub from IGDB, or keeps a stub when IGDB fails, with the
// immediate fetch queued (QueueFetch, run by FetchWorker) when the failure
// may pass. They take IGDB as the IGDB interface of the calls they make, so
// the package's tests run against an in-memory IGDB.
//
// A row is either a stub, the IGDB id and a title, or the full row mapped
// from IGDB metadata. Its rules:
//
//   - igdb_platform_ids and igdb_platform_names hold JSON arrays. Rows that
//     still hold the old comma-joined format are rewritten by the next
//     metadata refresh, not migrated.
//   - igdb_slug is NULL when IGDB gives none.
//   - cover_art_url holds IGDB's remote URL until a download succeeds, then
//     the cover's local path (igdb.CoverArtPath). It is NULL when IGDB has no
//     cover for the game. Fetch downloads the cover when the stored value is
//     not the local path of the current cover.
//   - igdb_game_type, igdb_parent_game_id and igdb_parent_game_title hold
//     IGDB's game type and the IGDB id and title of its parent game; a stub
//     has none of them. The parent is not a foreign key, as the parent game
//     is often not in the table.
//   - igdb_parent_game_slug is the parent's IGDB slug, so a page can link to
//     a parent the user does not have.
//   - igdb_version_parent_id, igdb_original_game_id, igdb_version_steps and
//     igdb_remake_of_game_id place the game among IGDB's versions of one game
//     (igdb.GameMetadata). The original and steps are NULL on a stub, and
//     when the fetch could not follow the steps, until the next fetch.
//   - igdb_has_dlc is whether IGDB lists any DLC or expansion of the game.
//     It is NULL on a stub and on a game not fetched since the column was
//     added, until the next metadata refresh.
//   - An existing row is never overwritten by an insert: EnsureStub and
//     Insert leave it alone, and only Write updates it.
package igdbgame

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

// IsStub reports whether g has no metadata from IGDB yet: a stub, or a row
// whose fetch has not run. A game IGDB has no summary for counts as one too,
// which only costs a fetch.
func IsStub(g *models.Game) bool {
	return g.Description == nil
}

// EnsureStub inserts a title-only row for id on db, usually the caller's
// transaction, and leaves an existing row alone.
func EnsureStub(ctx context.Context, db bun.IDB, id int32, title string) error {
	if _, err := db.NewRaw(
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now()) ON CONFLICT (id) DO NOTHING`,
		id, title,
	).Exec(ctx); err != nil {
		return fmt.Errorf("ensure game stub %d: %w", id, err)
	}
	return nil
}

// Insert inserts the full row mapped from f and reports whether it did. An
// existing row is left alone.
func Insert(ctx context.Context, db bun.IDB, f Fetched) (bool, error) {
	res, err := db.NewInsert().Model(toRow(f)).On("CONFLICT (id) DO NOTHING").Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("insert game %d: %w", f.Metadata.IgdbID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("insert game %d: %w", f.Metadata.IgdbID, err)
	}
	return n > 0, nil
}

// Write updates the row of id with f, on db, usually the caller's
// transaction, and reports whether the row exists. Unless f saved the cover,
// the cover keeps its local path when that is the path of f's cover;
// otherwise it becomes the remote URL, or NULL when IGDB has none.
func Write(ctx context.Context, db bun.IDB, id int32, f Fetched) (bool, error) {
	row := toRow(f)
	row.ID = id
	q := db.NewUpdate().Model(row).ExcludeColumn("id", "created_at", "game_metadata")
	if md := f.Metadata; !f.CoverSaved && md.CoverImageID != "" {
		q = q.Value("cover_art_url", "CASE WHEN cover_art_url = ? THEN cover_art_url ELSE ? END",
			igdb.CoverArtPath(md.CoverImageID), md.CoverArtURL)
	}
	res, err := q.WherePK().Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("write game %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("write game %d: %w", id, err)
	}
	return n > 0, nil
}

// DeleteUnreferenced deletes the rows that neither a user game nor an External
// game's match points to, and returns how many it deleted. Both foreign keys
// to games are NO ACTION (#1423): a row that gains a reference while the
// statement runs makes it fail with a foreign-key violation rather than lose
// that reference.
func DeleteUnreferenced(ctx context.Context, db bun.IDB) (int64, error) {
	res, err := db.NewRaw(
		`DELETE FROM games g
		 WHERE NOT EXISTS (SELECT 1 FROM user_games ug WHERE ug.game_id = g.id)
		   AND NOT EXISTS (SELECT 1 FROM external_games eg WHERE eg.resolved_igdb_id = g.id)`,
	).Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete unreferenced games: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete unreferenced games: %w", err)
	}
	return n, nil
}

// toRow maps f to a full games row: its cover is the local path when f saved
// it, else IGDB's remote URL.
func toRow(f Fetched) *models.Game {
	md := f.Metadata
	now := time.Now().UTC()
	row := &models.Game{
		ID:                         int32(md.IgdbID), //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
		Title:                      md.Title,
		Description:                md.Description,
		Genre:                      md.Genre,
		Developer:                  md.Developer,
		Publisher:                  md.Publisher,
		CoverArtUrl:                md.CoverArtURL,
		RatingAverage:              md.RatingAverage,
		RatingCount:                md.RatingCount,
		HowlongtobeatMain:          md.HowlongtobeatMain,
		HowlongtobeatExtra:         md.HowlongtobeatExtra,
		HowlongtobeatCompletionist: md.HowlongtobeatCompletionist,
		IgdbPlatformIds:            jsonArray(md.PlatformIDs),
		IgdbPlatformNames:          jsonArray(md.PlatformNames),
		GameModes:                  md.GameModes,
		Themes:                     md.Themes,
		PlayerPerspectives:         md.PlayerPerspectives,
		IgdbGameType:               md.GameType,
		IgdbHasDlc:                 &md.HasDLC,
		LastUpdated:                now,
		CreatedAt:                  now,
	}
	if md.IgdbSlug != "" {
		row.IgdbSlug = &md.IgdbSlug
	}
	if md.ParentGameID != nil {
		parent := int32(*md.ParentGameID) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
		row.IgdbParentGameID = &parent
		row.IgdbParentGameTitle = md.ParentGameTitle
		row.IgdbParentGameSlug = md.ParentGameSlug
	}
	row.IgdbVersionParentID = gameID(md.VersionParentID)
	row.IgdbOriginalGameID = gameID(md.OriginalGameID)
	row.IgdbRemakeOfGameID = gameID(md.RemakeOfGameID)
	if md.VersionSteps != nil {
		steps := int16(min(*md.VersionSteps, math.MaxInt16)) //nolint:gosec // capped to int16 above
		row.IgdbVersionSteps = &steps
	}
	if f.CoverSaved {
		p := igdb.CoverArtPath(md.CoverImageID)
		row.CoverArtUrl = &p
	}
	if md.ReleaseDate != nil {
		if t, err := time.Parse("2006-01-02", *md.ReleaseDate); err == nil {
			row.ReleaseDate = &t
		}
	}
	return row
}

// gameID is the IGDB game id as a games.id, or nil.
func gameID(id *int) *int32 {
	if id == nil {
		return nil
	}
	v := int32(*id) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
	return &v
}

// jsonArray is s as a JSON array, or nil when s is empty.
func jsonArray[T any](s []T) *string {
	if len(s) == 0 {
		return nil
	}
	b, _ := json.Marshal(s) //nolint:errcheck // marshaling a slice of ints or strings cannot fail
	str := string(b)
	return &str
}
