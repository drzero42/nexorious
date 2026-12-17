// Package backup creates, lists, deletes and restores backups. A backup is a
// tar.gz archive with a plain-SQL pg_dump of the database, the cover art and a
// manifest.json recording the migration version and checksums. The dump leaves
// out River's queue rows and the restore marker: they describe the running
// instance, not its data.
//
// pg_dump and psql are external tools, and only those of the database server's
// major version are used, never another (#1402). DiscoverClients finds pairs
// in PG_CLIENT_PATH, the distro locations and PATH, in that order, the first
// of each major winning; ClientFor reads the server's version on every call
// and returns its Client or a *NoClientError, searching again at most once a
// minute while there is none. A psql below the \restrict minimum counts as
// none. A restore resolves its client before writing the marker, and a load
// of a dump from a newer pg_dump than the server that fails is a
// *NewerDumpError.
//
// Service runs every backup, deletion, retention run and restore under one
// lock, and a second operation started meanwhile gets ErrOperationInProgress;
// other callers that must not overlap them take the same lock with Exclusive.
// CheckBackupPath, which only writes and deletes a file of its own, takes none.
// A backup can be restored only when its migration version lies inside the
// window the server sets (SetMigrationWindow, from internal/migrate);
// otherwise it is an IncompatibleBackupError.
//
// Retention lives here. ApplyRetention applies the admin's count or days
// policy after a scheduled or manual backup. The backups Nexorious takes
// before a step it cannot undo, pre-migration (CreatePreMigrationBackup, which
// a migration run calls through a hook) and pre-restore backups, follow one
// rule instead: the 3 newest of each kind are kept, whatever their age, and
// older ones of that kind are pruned under the lock when a new one is taken.
// ApplyRetention neither deletes nor counts them, and a restore's prune spares
// the archive being restored.
//
// A restore runs in a fixed order (#1341). It validates and extracts the
// archive and writes the restore marker (internal/restoremarker) before
// stopping anything, so a failure up to then changes nothing. After that it
// switches on maintenance mode, stops River, loads the dump and always ends by
// restarting the process (RestoreHooks): it never releases the lock or leaves
// maintenance mode itself. The marker tells the next start whether the database
// is whole or must wait for an operator.
package backup
