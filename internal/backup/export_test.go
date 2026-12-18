package backup

import (
	"context"
	"testing"
	"time"
)

// SetRunPgDumpForTest replaces the pg_dump run a backup makes.
func SetRunPgDumpForTest(t testing.TB, f func(Client, DBConnParams, string, time.Duration) error) {
	t.Helper()
	old := runPgDump
	runPgDump = f
	t.Cleanup(func() { runPgDump = old })
}

// DropSchemaSQL is the statement a restore drops the public schema with, with
// the given server-side limits.
func DropSchemaSQL(lockTimeout, statementTimeout time.Duration) string {
	return dropSchemaSQL(lockTimeout, statementTimeout)
}

// DropPublicSQL is the statement a restore drops the public schema with.
var DropPublicSQL = dropPublicSQL

// The server-side limits on a restore's drop, and how long psql may run.
const (
	DropLockTimeout      = dropLockTimeout
	DropStatementTimeout = dropStatementTimeout
	PsqlCommandTimeout   = psqlCommandTimeout
)

// PruneKindForTest prunes the backups of backupType as a new one of the kind
// does, sparing spare.
func PruneKindForTest(s *Service, backupType, spare string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneKindLocked(context.Background(), backupType, spare)
}
