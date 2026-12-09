package pool

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/logging"
)

// ImportedPool is one pool of an Import file.
type ImportedPool struct {
	Name    string
	Color   *string
	Filter  json.RawMessage
	Members []ImportedMember
}

// ImportedMember is a member of an imported pool, by IGDB id. A nil Position
// is a Candidate.
type ImportedMember struct {
	IGDBID   int32
	Position *int
}

// ApplyImport applies an Import's pools to the user's, additively. Each pool
// is found by name or created, then its members whose games are in the
// user's library join it; a member whose game is not there is skipped.
//
// An existing pool's name, color and filter are not changed, and the members
// the Import adds to it join as Candidates, so its Queue is left as it is. A
// pool the Import creates keeps the file's Queue positions. A filter that
// fails validation is dropped, with a warning: the pool is created with no
// filter and still gets its members.
//
// Each pool is applied in its own transaction, so a retry after a database
// error finds every pool either fully applied or not at all.
func ApplyImport(ctx context.Context, idb bun.IDB, userID string, pools []ImportedPool) error {
	for _, p := range pools {
		if err := idb.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			return applyImportedPool(ctx, tx, userID, p)
		}); err != nil {
			return fmt.Errorf("apply imported pool %q: %w", p.Name, err)
		}
	}
	return nil
}

func applyImportedPool(ctx context.Context, tx bun.Tx, userID string, p ImportedPool) error {
	filter, err := NormalizeFilter(p.Filter)
	if fe := (*FilterError)(nil); errors.As(err, &fe) {
		slog.WarnContext(ctx, "import: pool filter is invalid, pool created without it",
			"pool", p.Name, logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
		filter = nil
	} else if err != nil {
		return err
	}

	// RETURNING yields a row only when the insert happened, so created says
	// whether this Import made the pool.
	var poolID string
	created := true
	err = tx.NewRaw(
		`INSERT INTO pools (id, user_id, name, color, position, filter, created_at, updated_at)
		 VALUES (?, ?, ?, ?, COALESCE((SELECT MAX(position)+1 FROM pools WHERE user_id = ?), 0), ?, now(), now())
		 ON CONFLICT (user_id, name) DO NOTHING
		 RETURNING id`,
		uuid.NewString(), userID, p.Name, p.Color, userID, filter,
	).Scan(ctx, &poolID)
	if errors.Is(err, sql.ErrNoRows) {
		created = false
		err = tx.NewRaw(`SELECT id FROM pools WHERE user_id = ? AND name = ?`, userID, p.Name).Scan(ctx, &poolID)
	}
	if err != nil {
		return fmt.Errorf("find or create pool: %w", err)
	}

	for _, m := range p.Members {
		var ugID string
		err := tx.NewRaw(
			`SELECT id FROM user_games WHERE user_id = ? AND game_id = ?`, userID, m.IGDBID,
		).Scan(ctx, &ugID)
		if errors.Is(err, sql.ErrNoRows) {
			continue // the game was not imported
		}
		if err != nil {
			return fmt.Errorf("look up member: %w", err)
		}
		position := m.Position
		if !created {
			position = nil
		}
		if _, err := tx.NewRaw(
			`INSERT INTO pool_games (id, pool_id, user_game_id, position, created_at)
			 VALUES (?, ?, ?, ?, now())
			 ON CONFLICT (pool_id, user_game_id) DO NOTHING`,
			uuid.NewString(), poolID, ugID, position,
		).Exec(ctx); err != nil {
			return fmt.Errorf("insert member: %w", err)
		}
	}
	return nil
}
