# A backup format without the PostgreSQL client tools: research

Research for [#2084](https://github.com/drzero42/nexorious/issues/2084): whether Nexorious can
write and restore a Backup over its own database connection, so that backup and restore need
neither `pg_dump` nor `psql`, and how. Checked 2026-12-26 against the code on `main` and the
development database (PostgreSQL 19.0, migration `20261225000003`, 41 MB).

Markers used below:

- **[measured]**: run here, with a throwaway prototype that is not in the repository.
- **[read]**: read from the code or the database's catalog, not run.
- **[inferred]**: my conclusion, not tested.
- **[decided]**: a decision made while working through this issue.

## Summary

It can be done, and the prototype did it.

A Backup holds the rows of every table, as the server's own `COPY` text, and no schema. A
restore builds the schema from the migrations in the binary, up to the Backup's migration
version, and loads the rows into it. The decision and what it gives up are in
[ADR 0022](../adr/0022-a-backup-holds-data-and-the-schema-comes-from-the-migrations.md).

What the prototype showed **[measured]**:

- A backup and a restore over Bun's own driver, as the app's unprivileged role, with a second
  backup of the restored database byte-identical to the first.
- A schema rebuilt from 46 of the binary's 48 migrations is identical to the one the
  development database has at that version.
- Today's `database.sql` loads through a reader that takes only its `COPY` blocks and sequence
  values and runs no statement from the file, with the same byte-identical result.
- A Backup taken on PostgreSQL 19 restores into PostgreSQL 15, and one taken there restores
  into 19, byte-identical to the original.

Nothing outside backup and restore uses the client tools **[read]**, so they can go from the
container image, the packages and the code.

## What exists today

A Backup is a tar.gz with `database.sql` (a plain-SQL `pg_dump`), the cover art and
`manifest.json`. A restore drops the `public` schema and feeds `database.sql` to `psql`.

Both tools must be of the database server's major version (#1402). That costs **[read]**:

- three client packages in the container image (`postgresql17-client`, `18`, `19`), a
  dependency in the `.deb`/`.rpm`, a `database.clientPackage` option in the NixOS module, and
  a matching client to install by hand for the single binary;
- `internal/backup/clients.go` (428 lines) to find clients in `PG_CLIENT_PATH`, the distro
  paths and `PATH`, and match one to the server;
- `psql_restore.go` to run `psql` in restricted mode, because a restore runs SQL from an
  archive nothing vouches for, and is reachable without signing in before the first admin
  exists (ADR 0006);
- errors and an admin warning for a missing client, a `psql` too old for `\restrict`, and a
  dump from a newer `pg_dump` than the server;
- no backup or restore at all on PostgreSQL 15 and 16 with the container image, although
  Nexorious runs on them.

## The database, as a backup sees it

From the development database's catalog **[read]**:

| | |
|---|---|
| Tables in `public` | 38: 31 of the app's, 5 of River's, 2 of Bun's migration bookkeeping |
| Extensions | none besides `plpgsql` |
| Triggers, views | none |
| Functions, enum types | one each, both River's |
| Sequences | 4: two of Bun's bookkeeping, `river_job_id_seq`, `river_notification_id_seq` |
| Foreign keys | 40, none deferrable, none self-referencing, no cycles |
| Generated columns | one, `external_games.state` |
| Column types | `text`, `timestamptz`, `integer`, `boolean`, `jsonb`, `bigint`, `numeric`, `smallint`, `varchar`, `date`, `double precision`, `bytea`, `bit`, and arrays of `text`, `varchar` and `jsonb` |

Every object that is not a row comes from a Bun migration or from River's own migrations. A
migration may not need superuser rights (ADR 0006), so the app's role can create all of it.

## The format

**[decided]** The archive stays a tar.gz, with the manifest at version 2:

```
<backup id>/
  manifest.json
  data/<table>.copy      one per table
  cover_art/…
```

- **Which tables.** Every ordinary table in `public`, listed from the catalog when the backup
  is taken, not from a list in the code. A migration that adds a table or a column needs no
  change to backup or restore. Left out: every `river_*` table (today only the rows of
  `river_job` and `river_leader` are) and Bun's `bun_migrations` and `bun_migration_locks`,
  which the restore rebuilds.
- **A table's file** is what `COPY public.<table> (<columns>) TO STDOUT` sends, in PostgreSQL's
  text format. The server encodes and decodes every type; Nexorious only moves bytes, so there
  is no per-type or per-table code. Generated columns are left out of the column list.
- **The manifest** keeps `app_version`, `migration_version`, the backup type, the cover-art
  figures and the stats. It adds, for each table, its file, column names, row count and
  SHA-256; the value and `is_called` of each sequence outside Bun's bookkeeping, so River's job
  ids keep rising after a restore; and the server's PostgreSQL version, for information only.
  `database_file`, `database_size_bytes` and `database_checksum` go.
- **tar.gz, not zip.** One archive reader serves old and new Backups, the archive limits and
  their tests stay, and a release that knows only version 1 lists a version 2 Backup as
  unreadable ("unknown manifest version") instead of not seeing it **[read]**. A tar entry
  needs its size before its content, so each table is written to a temporary file first, as
  `database.sql` is today.

The secrets the app encrypts are stored as ciphertext, so they travel as any other value, and
still need the same `DB_ENCRYPTION_KEY` after a restore, as today.

### Session settings

A table's file is the server's text output, which depends on the session. The prototype's
files from the PostgreSQL 15 server differed from the originals in every table with a
timestamp: that server's `TimeZone` was `Europe/Copenhagen`, the other's `GMT`, so the same
instants were written with another offset **[measured]**. Nothing was lost, and loading them
back gave the original bytes. A backup should still pin what its output depends on, so that a
Backup does not vary with the server's configuration: `TimeZone` to `UTC`, `DateStyle` to
`ISO`, `IntervalStyle` to `postgres`, `extra_float_digits` to its default, `bytea_output` to
`hex` and `client_encoding` to `UTF8`. `pg_dump` sets most of these on its own session for the
same reason **[inferred]**.

## Taking a backup

One connection, one transaction opened with `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY`.
Every statement in it sees the snapshot of its first, which is how `pg_dump` gets a consistent
dump too. The table list, the column lists, every `COPY` and the sequence values are read
inside it.

`pg_dump` also locks every table against schema changes while it runs. A backup does not need
to: the Pre-migration backup is taken by the migration run itself, under the migration lock
**[read]**, and scheduled and manual backups run only once the server is Ready, when no
migration is pending **[inferred]**.

Bun's driver has what is needed: `pgdriver.CopyTo(ctx, conn, w, query)` streams a `COPY … TO
STDOUT` into a writer and reports the row count **[measured]**. Memory use does not grow with a
table's size, since rows are never held in Go **[inferred]**.

## Restoring

1. Validate the archive and the manifest, and check the Backup's migration version against the
   restore window, as today.
2. Drop and recreate `public`, over the app's own connection.
3. **Build the schema at the Backup's migration version**: run the Bun migrations whose name
   is not above it, then River's. Bun has no "migrate up to" option, but
   `migrations.NewMigrator` takes the set of migrations to run, so the restore gives it a set
   holding only those **[measured]**. An applied migration is never edited
   (`go doc ./internal/db/migrations`), which is what makes the rebuilt schema the right one.
4. **Check that the Backup fits**: its tables must be exactly the schema's, and each table's
   columns exactly that table's. **[decided]** A table or column the schema does not have
   refuses the restore; nothing is skipped. A mismatch means a wrong manifest or a tampered
   archive.
5. In one transaction: `TRUNCATE` every table in one statement (the migrations seeded some,
   and the Backup holds those rows too), `COPY … FROM STDIN` each table so that a table comes
   after every table it references, set the sequences, and compare each table's loaded row
   count with the manifest. **[decided]** A difference fails the restore.
6. Replace the cover art and settle the restore marker, as today. The next start migrates the
   database forward from the Backup's version, as it does after a restore today.

Everything in steps 2 to 5 ran as `nexorious_app`, which is not a superuser **[measured]**.
The load order is enough because there are no foreign-key cycles; a self-reference would also
load, since PostgreSQL checks a foreign key at the end of the statement **[inferred]**. Should
a migration ever add a cycle, the restore can drop and re-add the foreign keys around the load,
which a table's owner may do **[inferred]**; the prototype fails with an error on a cycle.

**A restore runs no SQL from the archive.** Table and column names from the manifest are
checked against the catalog and quoted before they are used; everything else is data. The
`\restrict` handling, and the worry behind it, are not needed for new Backups.

## Today's Backups

**[decided]** They stay restorable, without `psql`, for as long as they are inside the restore
window; the reader goes when a migration squash moves the window past the last release that
wrote them.

`database.sql` holds each table's rows as a block:

```
COPY public.tags (id, user_id, name, color, created_at, updated_at) FROM stdin;
<rows>
\.
```

The rows are the same text format the new files hold. A row can never be the line `\.`,
because a backslash in a value is written `\\`. So a reader finds a block by its `COPY` line
and its end by `\.`, checks the table and column names against the schema like any other
Backup, and streams the rows to `COPY … FROM STDIN`. Blocks for `river_*` and `bun_*` tables
are skipped by name; a block for any other unknown table refuses the restore. The sequence
values are the `SELECT pg_catalog.setval(…)` lines. Every other line of the file is ignored:
the schema comes from the migrations.

The prototype did this with a dump of the development database from `pg_dump` 19: 31 blocks
kept, 2 sequence values, 1,506 other lines ignored, and a backup of the result byte-identical
to a backup of the source **[measured]**. It made one pass to index the blocks and a second to
load them in order.

Two limits of what was measured:

- Only a `pg_dump` 19 dump was read. The block format has been the same for many major
  versions **[inferred]**; the implementation should test a dump from each client the image
  has shipped (17, 18 and 19).
- A line that starts with `COPY ` outside a block is taken as a block's start. In a dump of
  our schema nothing else starts that way **[inferred]**, and a line that does not parse
  refuses the restore.

A side effect: a `database.sql` written by a newer `pg_dump` than the server no longer fails
on statements the server does not know (the dump read here sets `transaction_timeout`, which
PostgreSQL 16 lacks), because those statements are not run **[inferred]**.

## Across PostgreSQL versions

**[decided]** "A Backup restores into any PostgreSQL version Nexorious runs on" becomes a
promise, tested in CI in both directions between the oldest supported version and the newest.

The prototype's Backup from PostgreSQL 19.0 restored into 15.20, the oldest version Nexorious
runs on, and a Backup taken there restored into 19.0, byte-identical to the original
**[measured]**. The schema is created by the migrations on the server being restored into, so
nothing in the archive belongs to a server version.

With that in CI, the main path of the PostgreSQL upgrade guide becomes: take a Backup, start
the new server, restore **[decided]**.

## Size and speed

On the development database (41 MB on disk, 35,223 rows in the app's tables) **[measured]**:

| | Today | Prototype |
|---|---|---|
| Data, uncompressed | 32,380,513 bytes (`database.sql`) | 32,324,214 bytes (31 files) |
| Data, gzipped | 5.34 MB | 5.33 MB |
| Backup, database part | not timed | 0.1 s |
| Restore, database part | not timed | 0.7 to 1.1 s, schema rebuild included |

The sizes are the same because both hold the same `COPY` text. A restore loads into tables
that already have their indexes and foreign keys, where `psql` builds them after the rows; on
a large library that is slower **[inferred]**, and it was not measured, since no large library
was at hand. The implementation should time a restore of a generated large library before the
format is final.

The implementation did (#2176), on 2026-12-27: a generated library of 100,000 games, each in one
user's Collection with one platform and one external game, plus 300,000 Job items and 200,000
Diff rows, on PostgreSQL 19 in a container on a developer machine. `database.sql` is 217 MiB
and the database 323 MB on disk. Two runs gave the same to within 0.3 s **[measured]**:

| | `pg_dump` / `psql` | Nexorious |
|---|---|---|
| Backup | 1.0 s, dump alone | 4.6 s, whole archive, written and verified |
| Restore, database part | 4.7 to 4.9 s | 16.2 to 16.5 s, schema rebuild included |
| Restore, whole | not timed | 18.0 to 18.2 s |

So a restore of a large library takes about 3.5 times as long as before, because the indexes and
foreign keys are kept up row by row. It is still far inside the time limit (5 minutes plus 2
seconds per MiB), and dropping and rebuilding indexes around the load was not worth its
complexity **[decided]**.

## The way back to the previous release

A release that knows only manifest version 1 cannot restore a Backup the new release wrote,
and there is no `database.sql` to load by hand. That includes the Pre-migration backup, the
way back from an upgrade.

**[decided]** The new binary gets a `nexorious restore <archive>` command, and no release
writes both formats. Going back to the previous release becomes: run the command with the new
release, then start the old one. It also replaces the hand-run `psql` steps after a failed
migration.

The command:

- loads the Backup and stops at the Backup's migration version; it never migrates forward;
- takes a Pre-restore backup first, and writes the restore marker, as a restore from the app
  does;
- holds the migration lock for the whole restore, so no migration run can start meanwhile;
- runs when the server is stopped, or stopped at the migration page or a database error page
  (on Helm the server serves the migration page in the same pod while an admin repairs a
  failed migration), and ends the other connections as a restore from the app does;
- refuses when a server is Ready and working, since it cannot stop that server's background
  work. The server holds a database lock while it is Ready, and the command tries to take it.

The release that brings the format says in its notes that the way back has changed.

## Removing the tools

**[decided]** In the same release as the format:

- the three client packages leave the container image, and the client dependency leaves the
  `.deb`/`.rpm`;
- client discovery, version matching, the restricted `psql` load, and the errors and the admin
  warning for a missing or unfit client go;
- `PG_CLIENT_PATH` is no longer read;
- the NixOS module's `database.clientPackage` is removed the usual way: a configuration that
  still sets it fails to evaluate, with a message that it is no longer needed;
- the two statements a restore runs through `psql` today (ending other connections, dropping
  the schema) run over the app's connection;
- the guides that name the tools change: `backups.md`, `upgrading.md`,
  `upgrading-postgresql.md`, `postgresql-versions.md`, `single-binary.md`, `nixos.md` and
  `configuration.md`.

The new format, the reader for today's Backups, the `restore` command and the removal ship in
one release: without the reader or the command, removing the tools would strand existing
Backups or the way back.

## Not covered

- A large library: the speed of a restore, and the temporary disk space a backup needs.
- Dumps written by `pg_dump` 17 and 18.
- The `restore` command, the lock a Ready server holds, and the tar.gz itself: the prototype
  wrote plain files to a directory.
