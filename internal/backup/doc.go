// Package backup creates, lists, deletes and restores backups. A backup is a
// tar.gz archive with a plain-SQL pg_dump of the database, the cover art and a
// manifest.json recording the migration version and checksums. pg_dump and
// psql are external tools (CheckTools at startup); without them backup or
// restore is unavailable. The dump leaves out River's queue rows and the
// restore marker: they describe the running instance, not its data.
//
// Service runs every backup, deletion, retention run and restore under one
// lock, and a second operation started meanwhile gets ErrOperationInProgress;
// other callers that must not overlap them take the same lock with Exclusive.
// A backup can be restored only when its migration version lies inside the
// window the server sets (SetMigrationWindow, from internal/migrate);
// otherwise it is an IncompatibleBackupError.
//
// A restore runs in a fixed order (#1341). It validates and extracts the
// archive and writes the restore marker (internal/restoremarker) before
// stopping anything, so a failure up to then changes nothing. After that it
// switches on maintenance mode, stops River, loads the dump and always ends by
// restarting the process (RestoreHooks): it never releases the lock or leaves
// maintenance mode itself. The marker tells the next start whether the database
// is whole or must wait for an operator.
package backup
