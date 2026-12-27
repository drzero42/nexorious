//go:build crossversion

package testdb

import "context"

// oldestImage is of the oldest PostgreSQL version Nexorious runs on
// (db.MinServerVersion); the cross-version test fails when the two differ. No
// Renovate comment: it moves with the minimum version, by hand.
const oldestImage = "postgres:15-alpine"

// StartOldest is Start on the oldest PostgreSQL version Nexorious runs on. It
// exists only under the crossversion build tag, so a plain go test run starts
// no second image.
func StartOldest(ctx context.Context) (*Container, error) {
	return start(ctx, oldestImage, containerOptions{user: "test", password: "test", database: "nexorious_test"})
}
