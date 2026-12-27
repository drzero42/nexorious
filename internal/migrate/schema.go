package migrate

import (
	"context"
	"fmt"

	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/uptrace/bun"
	bunmigrate "github.com/uptrace/bun/migrate"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

// migrationsUpTo is the set of migrations that builds the schema at version,
// or false when this binary does not have that version. v0.17.1's last
// migration names the baseline: the two schemas are the same.
func migrationsUpTo(version string) (*bunmigrate.Migrations, bool) {
	if version == MinRestorableMigration {
		version = baselineTimestamp
	}
	set := bunmigrate.NewMigrations()
	for _, m := range migrations.Migrations.Sorted() {
		if m.Name > version {
			break
		}
		set.Add(m)
		if m.Name == version {
			return set, true
		}
	}
	return nil, false
}

// CanBuildSchemaAt reports whether BuildSchemaAt can build the schema at
// version.
func CanBuildSchemaAt(version string) bool {
	_, ok := migrationsUpTo(version)
	return ok
}

// BuildSchemaAt creates the schema as it is at the migration version in an
// empty public schema: the app's migrations up to and including it, then all of
// River's. For v0.17.1 it records that release's own history, so v0.17.1 can run on
// it and a later release adopts it as usual. A restore loads a backup's rows into it. It takes no lock and does
// not look at the restore marker: the restore owns the database while it runs.
func BuildSchemaAt(ctx context.Context, db *bun.DB, version string) error {
	set, ok := migrationsUpTo(version)
	if !ok {
		return fmt.Errorf("build schema: this binary has no migration %q", version)
	}
	m := migrations.NewMigrator(db, set)
	if err := m.Init(ctx); err != nil {
		return fmt.Errorf("build schema: init: %w", err)
	}
	if _, err := m.Migrate(ctx); err != nil {
		return fmt.Errorf("build schema: %w", err)
	}
	if version == MinRestorableMigration {
		if err := unadopt(ctx, db); err != nil {
			return fmt.Errorf("build schema: %w", err)
		}
	}
	rm, err := rivermigrate.New(riverdatabasesql.New(db.DB), nil)
	if err != nil {
		return fmt.Errorf("build schema: River migrator: %w", err)
	}
	if _, err := rm.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("build schema: River: %w", err)
	}
	return nil
}
