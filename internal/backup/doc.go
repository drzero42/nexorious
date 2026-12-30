// Package backup creates, lists, deletes and restores backups. A backup is a
// tar.gz archive with one file of rows for every table, the cover art, the
// Custom covers and a
// manifest.json (ADR 0022). It holds no schema: a restore builds it from the
// migrations in the binary, up to the backup's migration version, and loads
// the rows into it. Everything runs over the app's own database role, and no
// SQL from an archive is ever run.
//
// The tables are read from the database's catalog, so a migration that adds a
// table or a column needs no change here. River's tables and Bun's bookkeeping
// are left out (leftOut); River's job id counter is kept. A table no migration
// makes is left out too, with a warning, and a restore, which would drop it, is
// refused while there is one. The rows are the
// server's COPY text, taken from one snapshot with the session settings they
// depend on fixed (pinSession), so a backup restores into any PostgreSQL
// version Nexorious runs on. A restore refuses a table or column the schema
// does not have, and a row count that differs from the manifest's: the load is
// one transaction. Backups of version 1 hold a pg_dump instead, whose rows and
// sequence values are read out of it and nothing else (sqldump.go).
//
// The manifest's checksums detect damage to an archive, and nothing more.
// They cover the contents of the files, not the names of the covers, and the
// cover counts and sizes are information only. Nothing signs a backup, so
// whoever edits an archive can rewrite its manifest: a restore is safe because
// it does not trust what it loads, not because the checksums match.
//
// Service runs every backup, deletion, retention run and restore under one
// lock, and a second operation started meanwhile gets ErrOperationInProgress;
// other callers that must not overlap them take the same lock with Exclusive.
// The lock covers receiving a restore upload too: RestoreFromUpload takes it
// before the upload is received, so one that cannot be restored is refused
// unread, and holds it without a gap until the restore ends.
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
// switches on maintenance mode, stops River, replaces the database and always
// ends by restarting the process (RestoreHooks): it never releases the lock or
// leaves maintenance mode itself. The marker tells the next start whether the
// database is whole or must wait for an operator.
//
// `nexorious restore` runs the same restore without a server, so without most
// of the hooks: it leaves the database at the backup's migration version. It
// may find an empty database or one an earlier restore left unfinished, which
// it does not back up first (inspectDatabase).
package backup
