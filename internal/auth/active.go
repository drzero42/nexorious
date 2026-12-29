package auth

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// UserIsActive reports whether the user exists and is not disabled, for a
// credential the middlewares do not check, such as a signed link.
func UserIsActive(ctx context.Context, db bun.IDB, userID string) (bool, error) {
	var active bool
	if err := db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND is_active)", userID,
	).Scan(&active); err != nil {
		return false, fmt.Errorf("find user: %w", err)
	}
	return active, nil
}
