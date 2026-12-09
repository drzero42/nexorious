package pool

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
)

// AddMember adds the user's game to the user's pool as a Candidate. Adding a
// member again is a no-op. It returns ErrNotFound for a pool and
// ErrUserGameNotFound for a game that is not the user's.
func AddMember(ctx context.Context, idb bun.IDB, userID, poolID, userGameID string) error {
	if err := assertOwned(ctx, idb, userID, poolID); err != nil {
		return err
	}
	ok, err := idb.NewSelect().Table("user_games").
		Where("id = ? AND user_id = ?", userGameID, userID).Exists(ctx)
	if err != nil {
		return &CheckError{What: "user game", Err: err}
	}
	if !ok {
		return ErrUserGameNotFound
	}
	return insertMember(ctx, idb, poolID, userGameID, nil)
}

// insertMember adds a member at position (nil for a Candidate); a game
// already in the pool keeps its row.
func insertMember(ctx context.Context, idb bun.IDB, poolID, userGameID string, position *int) error {
	if _, err := idb.NewRaw(`
		INSERT INTO pool_games (id, pool_id, user_game_id, position, created_at)
		VALUES (?, ?, ?, ?, now())
		ON CONFLICT (pool_id, user_game_id) DO NOTHING`,
		uuid.NewString(), poolID, userGameID, position,
	).Exec(ctx); err != nil {
		return fmt.Errorf("insert member: %w", err)
	}
	return nil
}

// AddMembers adds the user's games among userGameIDs to the user's pool as
// Candidates, in one statement, and returns how many joined. Ids that are not
// the user's games, and games already members, are skipped. It returns
// ErrNotFound for a pool that is not the user's.
func AddMembers(ctx context.Context, idb bun.IDB, userID, poolID string, userGameIDs []string) (int64, error) {
	if err := assertOwned(ctx, idb, userID, poolID); err != nil {
		return 0, err
	}
	if len(userGameIDs) == 0 {
		return 0, nil
	}
	res, err := idb.NewRaw(`
		INSERT INTO pool_games (id, pool_id, user_game_id, position, created_at)
		SELECT gen_random_uuid()::text, ?, ug.id, NULL, now()
		FROM user_games ug
		WHERE ug.user_id = ? AND ug.id IN (?)
		ON CONFLICT (pool_id, user_game_id) DO NOTHING`,
		poolID, userID, bun.List(userGameIDs),
	).Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("insert members: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("insert members: rows affected: %w", err)
	}
	return n, nil
}

// RemoveMember removes a game from the user's pool. It returns ErrNotFound
// when the pool is not the user's or the game is not a member.
func RemoveMember(ctx context.Context, idb bun.IDB, userID, poolID, userGameID string) error {
	res, err := idb.NewRaw(`
		DELETE FROM pool_games
		WHERE pool_id = ? AND user_game_id = ?
		  AND pool_id IN (SELECT id FROM pools WHERE user_id = ?)`,
		poolID, userGameID, userID,
	).Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete member: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete member: rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// SetQueue makes ids, in order, the Queue of the user's pool: each listed
// member gets its index as position and every other member is demoted to
// Candidate, in one transaction. Every id must already be a member, or it
// returns ErrNotAllMembers and changes nothing; ErrNotFound for a pool that is
// not the user's.
func SetQueue(ctx context.Context, idb bun.IDB, userID, poolID string, ids []string) error {
	return idb.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := assertOwned(ctx, tx, userID, poolID); err != nil {
			return err
		}
		if len(ids) > 0 {
			var members int
			if err := tx.NewSelect().Table("pool_games").
				Where("pool_id = ?", poolID).
				Where("user_game_id IN (?)", bun.List(ids)).
				ColumnExpr("COUNT(*)").Scan(ctx, &members); err != nil {
				return fmt.Errorf("count members: %w", err)
			}
			if members != countDistinct(ids) {
				return ErrNotAllMembers
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE pool_games SET position = NULL WHERE pool_id = ?`, poolID,
		); err != nil {
			return fmt.Errorf("demote members: %w", err)
		}
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx,
				`UPDATE pool_games SET position = ? WHERE pool_id = ? AND user_game_id = ?`,
				i, poolID, id,
			); err != nil {
				return fmt.Errorf("queue member %s: %w", id, err)
			}
		}
		return nil
	})
}

// LeaveAllPools removes the game from every pool. internal/usergame calls it
// inside its transaction when the game's play status changes from a
// non-Finished status to a Finished one; the gaps it leaves in a Queue are
// closed by the next SetQueue.
func LeaveAllPools(ctx context.Context, idb bun.IDB, userGameID string) error {
	if _, err := idb.NewRaw(`DELETE FROM pool_games WHERE user_game_id = ?`, userGameID).Exec(ctx); err != nil {
		return fmt.Errorf("leave all pools: %w", err)
	}
	return nil
}

// BecomesFinished reports whether a play-status change from one status to another is
// the transition that takes a game out of every pool.
func BecomesFinished(from, to enum.PlayStatus) bool {
	return !from.Finished() && to.Finished()
}

// countDistinct counts the distinct values of s.
func countDistinct(s []string) int {
	seen := make(map[string]struct{}, len(s))
	for _, v := range s {
		seen[v] = struct{}{}
	}
	return len(seen)
}
