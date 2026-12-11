package migrate_test

import (
	"path/filepath"
	"testing"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/repotest"
)

// TestDevFixtureIsRestorable fails when the dev instance's fixture backup
// (dev/fixture.tar.gz, loaded by the dev:reset devenv task) lies outside the
// window this binary restores. A change that moves MinRestorableMigration past
// it must first regenerate the fixture with the dev:fixture task, while the old
// one can still be restored (docs/agents/dev-instance.md).
func TestDevFixtureIsRestorable(t *testing.T) {
	path := filepath.Join(repotest.Root(t), "dev", "fixture.tar.gz")
	var svc backup.Service
	m, err := svc.ValidateArchive(path, true, migrate.LatestMigration(), migrate.MinRestorableMigration)
	if err != nil {
		t.Fatalf("dev/fixture.tar.gz cannot be restored by this binary: %v\n"+
			"Regenerate it with `devenv tasks run dev:fixture` before the restore baseline moves.", err)
	}
	t.Logf("fixture migration version %s, window %s..%s",
		m.MigrationVersion, migrate.MinRestorableMigration, migrate.LatestMigration())
}
