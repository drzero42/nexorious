package usergame

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pool"
)

// leavePoolsIfFinished takes the game out of every pool when its play status
// changes from a non-Finished status to a Finished one (ADR 0012).
func leavePoolsIfFinished(ctx context.Context, tx bun.IDB, ugID string, from, to enum.PlayStatus) error {
	if !pool.BecomesFinished(from, to) {
		return nil
	}
	return pool.LeaveAllPools(ctx, tx, ugID)
}
