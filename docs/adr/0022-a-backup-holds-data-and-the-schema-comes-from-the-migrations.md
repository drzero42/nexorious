# A Backup holds data, and the schema comes from the migrations

A Backup was a `pg_dump` of the database, restored by feeding it to `psql`. Both tools must be of the database server's major version, so the container image carried a client for every version it supported, other installs needed the right one installed, and Nexorious ran on servers it could not back up. A restore also ran whatever SQL the archive held, and a restore can be started without signing in before the first admin exists (ADR 0006).

We decided that Nexorious writes and restores a Backup itself, over its own database connection. A Backup holds the rows of every table, as the server's `COPY` text, and the migration version they belong to. It holds no schema. A restore builds the schema from the migrations in the binary, up to the Backup's version, loads the rows, and leaves migrating forward to the next start. A table or column the schema at that version does not have refuses the restore (#2084, [the research](../research/backup-format.md)).

## Considered options

- **Keep `pg_dump` and `psql`.** Rejected: every new PostgreSQL major version means another client to ship and match, and the single binary is not single.
- **Carry the schema in the Backup.** Rejected. Writing the schema without `pg_dump` means writing our own, and restoring it means running SQL from the archive again. The migrations already define the schema at every version.
- **Extend the library Export to the whole server.** Rejected: it would need code for every table and every column a migration adds. Reading the tables from the database's catalog needs none.
- **Write both formats for one release.** Rejected: it keeps the tools and their failures a release longer, to cover a way back that the new binary's `nexorious restore` command covers without them.

## Consequences

- A Backup cannot be loaded with `psql` by hand. Loading one outside the app is `nexorious restore <archive>`, which stops at the Backup's migration version, so it is also the way back to the release before an upgrade.
- A Backup can only be restored by a binary that holds the migrations up to its version. That was already so (the restore window); now the restore depends on those migrations to create the schema, so an applied migration must never be edited.
- A release that knows only the old format cannot restore a Backup a newer release wrote.
- A Backup restores into any PostgreSQL version Nexorious runs on, whichever version it was taken on. CI checks it.
- Backups from before this decision are read by taking the rows out of their `pg_dump` file and ignoring the rest, for as long as they are inside the restore window.
- River's tables are not in a Backup, only its job id counter. Work that was queued when the Backup was taken does not come back, as before.
