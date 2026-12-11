package jobdiff

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// DeleteOlderThan deletes the Diff rows recorded more than retentionDays days
// ago and returns how many it deleted.
func DeleteOlderThan(ctx context.Context, db bun.IDB, retentionDays int) (int64, error) {
	res, err := db.NewRaw(
		`DELETE FROM changes WHERE created_at < now() - make_interval(days => ?)`,
		retentionDays,
	).Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete old diff rows: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count deleted diff rows: %w", err)
	}
	return n, nil
}
