package jobdiff

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/usergame"
)

// RecordLibraryWrite records a sync's or a Rematch's library write: one
// status changed row per ownership upgrade, otherwise one added row (when
// added) or one already in library row. The sync worker passes
// w.Result.Created; a Rematch passes whether any write of the editions created
// the user game and this is the first item it completes in that Job.
func RecordLibraryWrite(ctx context.Context, db bun.IDB, jobID, userID string, w externalgame.LibraryWrite, added bool) error {
	ugID := w.Result.UserGameID
	upgraded := false
	for _, pc := range w.Result.PlatformChanges {
		if !pc.OwnershipUpgraded {
			continue
		}
		upgraded = true
		if _, err := db.NewRaw(
			`INSERT INTO changes (id, job_id, user_id, external_game_id, user_game_id, change_type, title, old_status, new_status, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, now())`,
			uuid.NewString(), jobID, userID, w.ExternalGameID, ugID, enum.ChangeStatusChanged, w.Title, pc.OldOwnership, pc.NewOwnership,
		).Exec(ctx); err != nil {
			return fmt.Errorf("record diff (status_changed): %w", err)
		}
	}
	var changeType enum.ChangeType
	switch {
	case added:
		changeType = enum.ChangeAdded
	case !upgraded:
		changeType = enum.ChangeAlreadyInLibrary
	default:
		return nil
	}
	return insertLibraryRow(ctx, db, jobID, userID, &w.ExternalGameID, ugID, changeType, w.Title)
}

// RecordImport records an import item's Acquire result, under the item's
// source title: added when it created the user game, updated when it added a
// platform or a tag, otherwise already in library.
func RecordImport(ctx context.Context, db bun.IDB, jobID, userID, title string, res usergame.Result) error {
	return insertLibraryRow(ctx, db, jobID, userID, nil, res.UserGameID, importChangeType(res), title)
}

// importChangeType is the list an import's Acquire result is recorded in.
func importChangeType(res usergame.Result) enum.ChangeType {
	if res.Created {
		return enum.ChangeAdded
	}
	for _, ch := range res.PlatformChanges {
		if ch.Created {
			return enum.ChangeUpdated
		}
	}
	if res.TagsAdded > 0 {
		return enum.ChangeUpdated
	}
	return enum.ChangeAlreadyInLibrary
}

func insertLibraryRow(ctx context.Context, db bun.IDB, jobID, userID string, externalGameID *string, userGameID string, changeType enum.ChangeType, title string) error {
	if _, err := db.NewRaw(
		`INSERT INTO changes (id, job_id, user_id, external_game_id, user_game_id, change_type, title, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, now())`,
		uuid.NewString(), jobID, userID, externalGameID, userGameID, changeType, title,
	).Exec(ctx); err != nil {
		return fmt.Errorf("record diff (%s): %w", changeType, err)
	}
	return nil
}

// RecordSkipped records a skipped External game: one skipped row, unless the
// Job already has one for an edition of the game (#1443). The dispatch (which
// may run again), the write stage and a Skip can each record the same game in
// one Job.
func RecordSkipped(ctx context.Context, db bun.IDB, jobID, userID, externalGameID, title string) error {
	if _, err := db.NewRaw(
		`INSERT INTO changes (id, job_id, user_id, external_game_id, change_type, title, created_at)
		 SELECT ?, ?, ?, ?, ?, ?, now()
		 WHERE NOT EXISTS (
		   SELECT 1
		     FROM changes c
		     JOIN external_games o ON o.id = c.external_game_id
		     JOIN external_games me ON me.id = ?
		    WHERE c.job_id = ? AND c.change_type = ? AND `+externalgame.SameEdition("o", "me")+`)`,
		uuid.NewString(), jobID, userID, externalGameID, enum.ChangeSkipped, title, externalGameID, jobID, enum.ChangeSkipped,
	).Exec(ctx); err != nil {
		return fmt.Errorf("record diff (skipped): %w", err)
	}
	return nil
}

// RecordRemoved records that an External game left the storefront's library,
// under its title: one removed row, unless another game that counts as the
// same game is still available (#1443). The sweep calls it once it has marked
// the game unavailable, and only when that changed the game, so a sweep run
// again writes nothing twice.
func RecordRemoved(ctx context.Context, db bun.IDB, jobID, userID, externalGameID string) error {
	if _, err := db.NewRaw(
		`INSERT INTO changes (id, job_id, user_id, external_game_id, change_type, title, created_at)
		 SELECT ?, ?, ?, eg.id, ?, eg.title, now()
		   FROM external_games eg
		  WHERE eg.id = ?
		    AND NOT EXISTS (
		      SELECT 1 FROM external_games o
		       WHERE o.id <> eg.id AND o.is_available AND `+externalgame.SameGame("o", "eg")+`)`,
		uuid.NewString(), jobID, userID, enum.ChangeRemoved, externalGameID,
	).Exec(ctx); err != nil {
		return fmt.Errorf("record diff (removed): %w", err)
	}
	return nil
}
