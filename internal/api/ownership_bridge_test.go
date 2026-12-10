package api

import (
	"context"

	"github.com/uptrace/bun"
)

// The queries below sit behind a handler's own ownership check, so a request
// cannot show whether they name the owner. These let the tests run them alone.

// DeleteJobForTest exposes deleteJob for cross-package tests.
func DeleteJobForTest(ctx context.Context, db *bun.DB, jobID, userID string) error {
	return deleteJob(ctx, db, jobID, userID)
}

// PoolMemberIDsForTest exposes loadPoolMembers for cross-package tests,
// returning the members' user game ids.
func PoolMemberIDsForTest(ctx context.Context, db *bun.DB, poolID, userID string) ([]string, error) {
	members, err := loadPoolMembers(ctx, db, poolID, userID)
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.UserGameID
	}
	return ids, err
}
