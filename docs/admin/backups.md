---
sidebar:
  order: 14
---

# Backups and restore

Under **Backup / Restore** you manage the instance's data backups.

- **Schedule** — back up manually only, or daily, or weekly, at a time (and, for weekly, a day) you choose.
- **Retention** — keep either the most recent *N* backups or everything newer than a set age; older ones are pruned automatically. Pre-migration and pre-restore backups are left out: retention neither deletes them nor counts them against your own. Nexorious keeps the 3 most recent of each of those two kinds, whatever their age, and deletes older ones of the same kind each time it takes a new one, with or without a schedule. A restore never deletes the backup it is restoring, even when that is an older pre-restore backup.
- **Manual backup** — create one immediately with a single button.
- **The backups list** — each backup shows its type (scheduled, manual, or one of the automatic ones: pre-restore, and [pre-migration](upgrading.md#the-pre-migration-backup)), when it was made, and its size. You can **download** any backup to keep off-server, **delete** ones you don't need, and **upload** a backup file from elsewhere.
- **Restore** — restoring replaces the instance's current data with the backup's, so it's guarded by a confirmation and automatically takes a fresh "pre-restore" backup first, giving you a way back if a restore wasn't what you wanted. See [What a restore does](#what-a-restore-does).

Backups and restores are produced by the standard PostgreSQL client tools — `pg_dump` writes each backup and `psql` applies a restore — and Nexorious uses the ones of your database server's major version. The container image ships several versions, the Nix package one, and on native-package and single-binary installs you install the one matching your server. Which server versions each deployment can back up, where Nexorious looks for the tools, and what happens without them: [PostgreSQL versions](postgresql-versions.md).

A backup holds your data, not the background work that was queued when it was taken: queued and running background jobs are left out. Notifications that were still waiting to be sent at that moment are therefore not sent after the backup is restored.

Neither tool may run forever, but the limit grows with your data: `pg_dump` gets 5 minutes plus 2 seconds for every MiB the database takes up, and a restore's `psql` gets 5 minutes plus 2 seconds for every MiB of the backup's `database.sql`. A run that goes over is stopped, and the backup or restore fails with "timed out". A restore on a running instance starts with a pre-restore backup, so a dump that times out there stops the restore before anything has changed.

A restore loads the backup's `database.sql` with `psql` in restricted mode, so psql commands in a backup file (such as `\!`, which runs a shell command) are refused and abort the restore; a backup can only change the database. This needs a `psql` with the `\restrict` command (the minimum versions are in [PostgreSQL versions](postgresql-versions.md)); without one the restore is refused before anything changes. Backup files made by earlier Nexorious versions still restore. A restore runs as one transaction: if any statement in the backup fails, nothing from it is kept, and Nexorious then rolls back to the pre-restore backup when one was taken.

The SQL in a backup still runs as Nexorious's database role, so **the role in `DATABASE_URL` must not be a PostgreSQL superuser**. See [Database role](database-role.md).

Keeping backups somewhere off the server, especially before upgrades, is the safest habit while the project is still moving quickly. `nexctl backup create --download` takes a backup and downloads it in one step; `--out PATH` picks the file, and `--out -` writes the archive to stdout.

## What a restore does

A restore first checks what it can without changing anything: that the backup file is intact (its checksums match), that it was made by a version this server can restore, that the PostgreSQL client tools of the server's major version are there (see [PostgreSQL versions](postgresql-versions.md)), and that the database role may create the schema `nexorious_restore`, where the restore records its progress. If any of that fails, the restore is refused and nothing changes.

Otherwise it goes on, in this order:

1. The server goes into maintenance mode. Requests other than `/health` and the backup pages answer "restore in progress", and backups, backup deletions, retention clean-ups and changes to the backup schedule are refused until the restore is over.
2. All background work stops at once, without waiting for it to finish. If it has not stopped within 30 seconds, the restore gives up with nothing restored.
3. The pre-restore backup is taken (not for a restore from the setup screen of a fresh install, where there is nothing to keep). If it fails, nothing is restored.
4. The database is replaced with the backup's. If loading the backup fails, the pre-restore backup is loaded back. A failed restore from the setup screen leaves an empty database, back at the setup screen.
5. The restored database is migrated if it is older than the server.
6. The server answers the request and then **restarts itself**, however the restore ended, success or failure. It keeps its process id, so Docker, Kubernetes and systemd see no exit; it is unreachable for a few seconds while it starts again. If the restart itself fails, the process exits and relies on your supervisor to start it again: the Compose file sets `restart: unless-stopped` for this.

**Work that was running or waiting is cancelled, not resumed**, whether the restore succeeded, failed or was rolled back. After the restart no Job is active: every Job that was pending or running is shown as failed with "interrupted by a restore". In practice:

- an import has to be uploaded again, including one that was waiting for you to match its Unmatched games;
- an export has to be started again;
- an interrupted sync is picked up by the next sync; Unmatched games stay Unmatched, since they never wait on a sync.

The restored database has its own sessions, so you usually have to log in again.

The admin page, the setup screen and `nexctl backup restore` / `nexctl setup restore` wait for the server to come back before they report the result. The browser then moves on to the login page (or the setup screen, after a failed restore from it) and shows the result there. They keep waiting as long as the server reports a restore still in progress, even when a proxy has given up on the request, and give up two minutes after it stops doing so. Then check the server logs.

Do not stop the server while a restore runs. A load cut off that way leaves the database in the state described below.

The restore needs room in the server's temporary directory (`/tmp`): it extracts the backup there and, while that is still there, stages the pre-restore backup (a database dump and a copy of the cover art). If it has to roll back, it extracts the pre-restore backup there as well. An uploaded backup file also passes through it. Allow roughly twice the uncompressed size of a backup, plus the upload. The Helm chart limits `/tmp` to 2 GiB; raise `nexorious.tmpDir.sizeLimit` if your backups are larger.

## When a restore did not finish

A restore records its progress in the database, in a table of its own, `nexorious_restore.marker`, which the restore itself never drops. If a restore failed and could not be rolled back, or the server stopped in the middle of one, the row says `restoring`: the database may be only partly loaded. Nexorious then refuses to use it until you have dealt with it, across restarts:

- The server shows a **Restore Did Not Finish** page naming the backup that was being restored and the pre-restore backup, if one was taken. `/health` reports the status `restore_failed`. Every other page and API route is refused, the migration page included.
- The server does not migrate the database and does not start background work, with or without `serve --migrate`.
- `nexorious migrate` exits with an error naming the marker. `nexorious migrate status` prints `state=restore_failed` and changes nothing.

> **On Helm, the reason is in the init container's log.** The chart runs `nexorious migrate` in its `migrate` init container. When it refuses, after a restore that did not finish or on a [PostgreSQL version Nexorious does not run on](deploying.md), the pod stays in its init phase and the server's error page is never served: look at the init container's log (`kubectl logs <pod> -c migrate`).

To recover, connect to the database with `psql` as the role in `DATABASE_URL` and look at the row:

```sql
SELECT * FROM nexorious_restore.marker;
```

If the data needs reloading, load a backup by hand. `pre_restore_backup_id` names the backup taken just before the restore, at `$BACKUP_PATH/<id>.tar.gz`; any other backup works too. The archive holds a directory named after the backup, with `database.sql` and `cover_art/` in it:

```sh
mkdir /tmp/recover && tar -xzf "$BACKUP_PATH/<id>.tar.gz" -C /tmp/recover
psql "$DATABASE_URL" -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
psql "$DATABASE_URL" --single-transaction -v ON_ERROR_STOP=1 -f /tmp/recover/<id>/database.sql
```

Then copy `/tmp/recover/<id>/cover_art/` over `$STORAGE_PATH/cover_art/`.

When the database is in the state you want, **set the phase to `cleanup`** and restart the server:

```sql
UPDATE nexorious_restore.marker SET phase = 'cleanup';
```

Always set `cleanup`; never delete the row. On the next start, before the server reports ready, Nexorious clears whatever was in flight when the restore began: it empties the background queue and marks every Job that was still pending or running as failed with "interrupted by a restore", cancelling its unfinished items. Then it deletes the row and starts as usual, offering the migration page if the loaded backup is older than the server.
