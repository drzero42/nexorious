package twofactor

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	})
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if err := testdb.Empty(context.Background(), testDB, "users", "user_sessions"); err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}
