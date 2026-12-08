package joblifecycle

import (
	"context"
	"database/sql"
	"fmt"
	"os"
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

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	db, err := testdb.Open(context.Background(), testdb.WithRiver())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	testDB = db.DB

	testRC, err = river.NewClient(riverdatabasesql.New(testDB.DB), &river.Config{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "river client: %v\n", err)
		return 1
	}
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`TRUNCATE TABLE users, jobs, job_items, river_job, events RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}
