// Package igdbgame owns the games row of an IGDB game (ADR 0011): it is the
// only code that inserts, updates or deletes a games row. The API, Import,
// the metadata refresh, the External game module and the scheduler call it.
// It imports none of internal/joblifecycle, internal/worker/tasks or
// internal/api.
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
//     cover for the game.
//   - An existing row is never overwritten by an insert: EnsureStub and
//     Insert leave it alone, and only Write updates it.
package igdbgame

import (
	"context"
	"encoding/json"
	"fmt"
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

// Insert inserts the full row mapped from md and reports whether it did. An
// existing row is left alone. The row takes IGDB's remote cover URL; the
// caller records a downloaded cover with SetLocalCover.
func Insert(ctx context.Context, db bun.IDB, md *igdb.GameMetadata) (bool, error) {
	res, err := db.NewInsert().Model(toRow(md)).On("CONFLICT (id) DO NOTHING").Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("insert game %d: %w", md.IgdbID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("insert game %d: %w", md.IgdbID, err)
	}
	return n > 0, nil
}

// Write updates the row of id with md, on db, usually the caller's
// transaction, and reports whether the row exists. The cover keeps its local
// path when that is the path of md's cover; otherwise it becomes md's remote
// URL, or NULL when md has none.
func Write(ctx context.Context, db bun.IDB, id int32, md *igdb.GameMetadata) (bool, error) {
	row := toRow(md)
	row.ID = id
	var localCover *string
	if md.CoverImageID != "" {
		p := igdb.CoverArtPath(md.CoverImageID)
		localCover = &p
	}
	res, err := db.NewUpdate().Model(row).
		ExcludeColumn("id", "created_at", "game_metadata").
		Value("cover_art_url", "CASE WHEN cover_art_url = ? THEN cover_art_url ELSE ? END", localCover, md.CoverArtURL).
		WherePK().
		Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("write game %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("write game %d: %w", id, err)
	}
	return n > 0, nil
}

// SetLocalCover records that the cover with imageID was downloaded for the
// row of id: cover_art_url becomes its local path.
func SetLocalCover(ctx context.Context, db bun.IDB, id int32, imageID string) error {
	if _, err := db.NewRaw(
		`UPDATE games SET cover_art_url = ? WHERE id = ?`, igdb.CoverArtPath(imageID), id,
	).Exec(ctx); err != nil {
		return fmt.Errorf("set local cover of game %d: %w", id, err)
	}
	return nil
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

// toRow maps md to a full games row with IGDB's remote cover URL.
func toRow(md *igdb.GameMetadata) *models.Game {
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
		LastUpdated:                now,
		CreatedAt:                  now,
	}
	if md.IgdbSlug != "" {
		row.IgdbSlug = &md.IgdbSlug
	}
	if md.ReleaseDate != nil {
		if t, err := time.Parse("2006-01-02", *md.ReleaseDate); err == nil {
			row.ReleaseDate = &t
		}
	}
	return row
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
