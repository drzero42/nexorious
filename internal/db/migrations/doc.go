// Package migrations embeds the SQL schema migrations and registers them with
// Bun's migrator in Migrations; NewMigrator builds the one Bun migrator every
// set-up uses.
//
// A schema change is a new file pair named
// YYYYMMDD<nnnnnn>_name.tx.up.sql / YYYYMMDD<nnnnnn>_name.tx.down.sql; an
// applied migration is never edited. The rule for every file, checked by
// TestMigrationFilesRunInATransaction:
//
//   - It is a transactional file (.tx.up.sql / .tx.down.sql). Bun runs it in
//     one transaction, and NewMigrator records the migration on that same
//     transaction, so a migration that fails leaves neither its changes nor
//     its record behind and the next run applies it again. Bun would run a
//     plain .up.sql outside a transaction, with the record written separately.
//   - It has no transaction control of its own (BEGIN, COMMIT, ROLLBACK, START
//     TRANSACTION, SAVEPOINT, END). A COMMIT ends the transaction early, and
//     what follows it, the record included, is then on its own.
//   - It has no statement that cannot run inside a transaction (CREATE INDEX
//     CONCURRENTLY, VACUUM, ALTER TYPE ... ADD VALUE). A migration that needs
//     one needs its own decision on how it is recorded.
package migrations
