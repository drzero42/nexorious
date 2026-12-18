package joblifecycle

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/riverqueue/river"
	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var (
	testDB *bun.DB
	testRC *river.Client[*sql.Tx]
)

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		var err error
		testDB = db.DB

		testRC, err = river.NewClient(riverdatabasesql.New(testDB.DB), &river.Config{})
		if err != nil {
			return fmt.Errorf("river client: %w", err)
		}
		return nil
	}, testdb.WithRiver())
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if err := testdb.Empty(context.Background(), testDB,
		"users", "jobs", "job_items", "river_job", "events",
	); err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}
