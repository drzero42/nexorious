package loginlimit

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	db, err := testdb.Open(context.Background())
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
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `TRUNCATE login_failures`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}
