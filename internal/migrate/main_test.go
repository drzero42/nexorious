package migrate_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"github.com/drzero42/nexorious/internal/testdb"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

// testDSN is the postgres:// connection string for the single shared container
// used by every test in this package.
var testDSN string

// controlDB is a long-lived handle used solely to reset the schema between
// tests; tests open their own handles via makeBunDB so they can close them
// mid-test without disturbing the reset machinery.
var controlDB *bun.DB

// TestMain starts ONE postgres container for the whole package. Unlike the
// data-layer packages it does NOT run migrations here: the migrate package
// tests the migrator itself, so most tests need a pristine, un-migrated
// database. resetPublicSchema gives each test that fresh slate cheaply, without
// paying for a new container per test.
func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	ctr, err := testdb.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := ctr.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	testDSN = ctr.DSN

	controlDB = bun.NewDB(
		sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(testDSN))),
		pgdialect.New(),
	)
	defer func() { _ = controlDB.Close() }()

	return m.Run()
}

// resetPublicSchema drops and recreates the public schema on the shared
// container, returning a pristine, un-migrated database to the caller. All
// nexorious objects live in public, apart from the restore marker schema, which
// is dropped too, so this is a complete reset. Tests run sequentially, so the prior test's handle is
// already closed by the time this runs.
func resetPublicSchema(t *testing.T) {
	t.Helper()
	if _, err := controlDB.ExecContext(context.Background(),
		`DROP SCHEMA IF EXISTS nexorious_restore CASCADE; DROP SCHEMA public CASCADE; CREATE SCHEMA public; GRANT ALL ON SCHEMA public TO public;`); err != nil {
		t.Fatalf("resetPublicSchema: %v", err)
	}
}
