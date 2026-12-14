package ratelimit_test

import (
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the single shared *bun.DB for all postgres rate-limiter tests.
var testDB *bun.DB

// TestMain starts one postgres container, migrated once, shared across every
// test in the package.
func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	})
}
