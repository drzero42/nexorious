package dlcimport

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/logging"
)

// QueueForParent queues the check of the user's storefront game
// parentExternalID when it has Owned extras: the match worker calls it once it
// matched the game. Call it after commit; a failure is logged only, as the
// next sync checks the game again.
func QueueForParent(ctx context.Context, db bun.IDB, rc *river.Client[pgx.Tx], userID, storefront, parentExternalID string) {
	var has bool
	if err := db.NewRaw(
		`SELECT EXISTS (SELECT 1 FROM owned_extras WHERE user_id = ? AND storefront = ? AND parent_external_id = ?)`,
		userID, storefront, parentExternalID,
	).Scan(ctx, &has); err != nil {
		slog.WarnContext(ctx, "dlcimport: check a game for owned extras", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return
	}
	if has {
		insert(ctx, rc, []CheckArgs{{UserID: userID, Storefront: storefront, ParentExternalID: parentExternalID}})
	}
}

// QueueForMatch queues the check of every game of the user matched to igdbID
// that has Owned extras: a Decision calls it once it matched the user's games.
// Call it after commit; a failure is logged only.
func QueueForMatch(ctx context.Context, db bun.IDB, rc *river.Client[pgx.Tx], userID string, igdbID int32) {
	checks, err := matchedParents(ctx, db, userID, igdbID)
	if err != nil {
		slog.WarnContext(ctx, "dlcimport: find matched games with owned extras", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return
	}
	insert(ctx, rc, checks)
}

// matchedParents returns a check of each of the user's games matched to
// igdbID that has Owned extras.
func matchedParents(ctx context.Context, db bun.IDB, userID string, igdbID int32) ([]CheckArgs, error) {
	var checks []CheckArgs
	err := db.NewRaw(`
		SELECT DISTINCT eg.user_id, eg.storefront, eg.external_id AS parent_external_id
		FROM external_games eg
		JOIN owned_extras oe ON oe.user_id = eg.user_id AND oe.storefront = eg.storefront
			AND oe.parent_external_id = eg.external_id
		WHERE eg.user_id = ? AND eg.resolved_igdb_id = ?
		ORDER BY parent_external_id`,
		userID, igdbID,
	).Scan(ctx, &checks)
	return checks, err
}

func insert(ctx context.Context, rc *river.Client[pgx.Tx], checks []CheckArgs) {
	if len(checks) == 0 {
		return
	}
	if rc == nil {
		slog.WarnContext(ctx, "dlcimport: river client unavailable, skipping the DLC check", logging.Cat(logging.CategoryConfig))
		return
	}
	params := make([]river.InsertManyParams, len(checks))
	for i, c := range checks {
		params[i] = river.InsertManyParams{Args: c}
	}
	if _, err := rc.InsertMany(ctx, params); err != nil {
		slog.WarnContext(ctx, "dlcimport: enqueue the DLC check failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}
