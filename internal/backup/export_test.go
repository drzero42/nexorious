package backup

import (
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

// DropPublicSQL is the statement a restore drops the public schema with.
const DropPublicSQL = dropPublicSQL
