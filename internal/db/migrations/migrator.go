package migrations

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	bunmigrate "github.com/uptrace/bun/migrate"
)

// migrationsTable is the table Bun records applied migrations in.
const migrationsTable = "bun_migrations"

// NewMigrator builds the Bun migrator for set on db. It is the one place a
// Bun migrator is built (a guard test fails on any other call to
// bunmigrate.NewMigrator), so every set-up, the application's and the tests',
// records migrations the same way:
//
//   - Every migration runs in a transaction, and its row in bun_migrations is
//     written on that same transaction (recordOnTx), so a migration and its
//     record commit together or not at all. A migration not running in a
//     transaction is refused before any of its statements run (requireTx).
//   - The row is written there with a plain insert. Init adds a unique index
//     on bun_migrations(name) (WithUpsert), which makes a second run that
//     overlaps with the first fail on the index instead of applying a file
//     twice.
//   - Bun's own recording runs after the commit (WithMarkAppliedOnSuccess), as
//     an upsert onto the row already written. If it fails, the migration is
//     still applied and recorded.
//
// Init must run before a run so the index exists: bun_migrations may have
// been replaced by a copy without it (a backup made by an earlier release).
func NewMigrator(db *bun.DB, set *bunmigrate.Migrations) *bunmigrate.Migrator {
	return bunmigrate.NewMigrator(db, set,
		bunmigrate.WithTableName(migrationsTable),
		bunmigrate.WithMarkAppliedOnSuccess(true),
		bunmigrate.WithUpsert(true),
		bunmigrate.BeforeMigration(requireTx),
		bunmigrate.AfterMigration(recordOnTx),
	)
}

// requireTx refuses a migration that does not run in a transaction, before
// its statements run: its changes and its record could not commit together.
// Bun runs a file in a transaction only when it is named .tx.up.sql /
// .tx.down.sql.
func requireTx(_ context.Context, db bun.IConn, m *bunmigrate.Migration) error {
	if _, ok := db.(bun.Tx); !ok {
		return fmt.Errorf("migration %s does not run in a transaction; name its files .tx.up.sql / .tx.down.sql", m.Name)
	}
	return nil
}

// recordOnTx writes the migration's record on the transaction it ran on. Bun
// runs the hook after an up file and after a down file alike: a migration
// being applied has no ID yet and gets its row inserted, one being rolled back
// was read from bun_migrations and has its row deleted.
func recordOnTx(ctx context.Context, db bun.IConn, m *bunmigrate.Migration) error {
	tx, ok := db.(bun.Tx)
	if !ok {
		return fmt.Errorf("migration %s: record: not in a transaction", m.Name)
	}
	if m.ID != 0 {
		if _, err := tx.NewDelete().
			Model((*bunmigrate.Migration)(nil)).
			ModelTableExpr(migrationsTable).
			Where("id = ?", m.ID).
			Exec(ctx); err != nil {
			return fmt.Errorf("migration %s: unrecord: %w", m.Name, err)
		}
		return nil
	}
	// A copy, so the ID the insert returns does not end up on m: Bun's own
	// recording after the commit inserts m and must not name an id.
	row := bunmigrate.Migration{Name: m.Name, GroupID: m.GroupID}
	if _, err := tx.NewInsert().
		Model(&row).
		ModelTableExpr(migrationsTable).
		Exec(ctx); err != nil {
		return fmt.Errorf("migration %s: record: %w", m.Name, err)
	}
	return nil
}
