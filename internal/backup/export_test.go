package backup

import (
	"context"
	"testing"
	"time"
)

// OnDumpForTest makes a backup call f before it reads the database; an error
// from f fails the backup.
func OnDumpForTest(t testing.TB, f func() error) {
	t.Helper()
	orig := dumpDatabase
	t.Cleanup(func() { dumpDatabase = orig })
	dumpDatabase = func(ctx context.Context, s *Service, dir string, m *Manifest) error {
		if err := f(); err != nil {
			return err
		}
		return orig(ctx, s, dir, m)
	}
}

// OnDropForTest makes a restore call f instead of dropping the public schema.
func OnDropForTest(t testing.TB, f func() error) {
	t.Helper()
	orig := dropPublic
	t.Cleanup(func() { dropPublic = orig })
	dropPublic = func(context.Context, *Service) error { return f() }
}

// OnLoadForTest makes a restore call f before it loads the database; an error
// from f fails the load.
func OnLoadForTest(t testing.TB, f func() error) {
	t.Helper()
	orig := loadDatabase
	t.Cleanup(func() { loadDatabase = orig })
	loadDatabase = func(ctx context.Context, s *Service, data *databaseRows) error {
		if err := f(); err != nil {
			return err
		}
		return orig(ctx, s, data)
	}
}

// DropPublicWithin drops the public schema as a restore does, with other
// server-side limits.
func DropPublicWithin(s *Service, lockTimeout, statementTimeout time.Duration) error {
	return s.dropPublicWithin(context.Background(), lockTimeout, statementTimeout)
}

// PruneKindForTest prunes the backups of backupType as a new one of the kind
// does, sparing spare.
func PruneKindForTest(s *Service, backupType, spare string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneKindLocked(context.Background(), backupType, spare)
}
