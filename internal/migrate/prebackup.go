package migrate

import (
	"context"
	"fmt"

	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/uptrace/bun"
	bunmigrate "github.com/uptrace/bun/migrate"
)

// PreMigrationBackup is how a migration run takes its pre-migration backup
// (#1833). The server and the migrate command build it on internal/backup,
// which this package does not import.
type PreMigrationBackup struct {
	// Take takes the backup and returns its ID and archive path.
	Take func(ctx context.Context) (id, path string, err error)
	// Skip skips the backup (SKIP_PRE_MIGRATION_BACKUP=true or
	// `nexorious migrate --skip-backup`). Every run that skips it says so.
	Skip bool
}

// SetPreMigrationBackup sets how a run takes its pre-migration backup. A
// Migrator without one (tests) takes none.
func (mg *Migrator) SetPreMigrationBackup(b PreMigrationBackup) {
	mg.preBackup = b
}

// needsPreMigrationBackup reports whether a run that classified the database
// as decision, with applied applied, has something to back up: a database to
// adopt, or one that is not fresh (some migration applied) with a Bun or River
// migration pending. The caller holds the migration lock.
func needsPreMigrationBackup(ctx context.Context, runDB *bun.DB, runMig *bunmigrate.Migrator, decision adoptDecision, applied bunmigrate.MigrationSlice) (bool, error) {
	if decision == decisionAdopt {
		return true, nil
	}
	if len(applied) == 0 {
		return false, nil
	}
	ms, err := runMig.MigrationsWithStatus(ctx)
	if err != nil {
		return false, fmt.Errorf("read pending: %w", err)
	}
	if len(ms.Unapplied()) > 0 {
		return true, nil
	}
	riverPending, err := riverNeedsMigrationOn(ctx, runDB)
	if err != nil {
		return false, fmt.Errorf("read pending River migrations: %w", err)
	}
	return riverPending, nil
}

// riverNeedsMigrationOn is riverNeedsMigration on db.
func riverNeedsMigrationOn(ctx context.Context, db *bun.DB) (bool, error) {
	riverMig, err := rivermigrate.New(riverdatabasesql.New(db.DB), nil)
	if err != nil {
		return false, err
	}
	res, err := riverMig.Validate(ctx, nil)
	if err != nil {
		return false, err
	}
	return !res.OK, nil
}
