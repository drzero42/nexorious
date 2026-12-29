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

Nexorious writes and restores backups itself, over its own database connection; it needs no PostgreSQL client tools. A backup is a `.tar.gz` with the rows of every table, one file per table, the cover art, users' [custom covers](../user/library.md#custom-covers), and a manifest saying which Nexorious release and which database schema version (migration) it belongs to. It holds no schema: a restore creates the tables from the migrations built into Nexorious and loads the rows into them. A backup restores into any PostgreSQL version Nexorious runs on, whichever version it was taken on (see [PostgreSQL versions](postgresql-versions.md)).

A backup holds your data, not the background work that was queued when it was taken: queued and running background jobs are left out. Notifications that were still waiting to be sent at that moment are therefore not sent after the backup is restored.

A backup or a restore of the database may not run forever, but the limit grows with your data: 5 minutes plus 2 seconds for every MiB. One that goes over is stopped and fails. A restore on a running instance starts with a pre-restore backup, so if that one times out, nothing has changed.

A restore loads all rows in one transaction and runs no SQL from the backup file. It refuses a backup with a table or column the schema does not have, and one where a table's number of rows is not what the manifest says. If the load fails, Nexorious rolls back to the pre-restore backup when one was taken.

Keep tables of your own out of Nexorious's `public` schema. A backup leaves them out and logs a warning, and a restore, which would delete them, is refused while they are there. Put them in another schema or another database.

A backup made before Nexorious had custom covers still restores. The restore replaces the covers too, so the server has no custom covers afterwards.

Backups made by Nexorious 0.119 and earlier hold a `database.sql` instead. They still restore: Nexorious reads the rows out of that file and ignores everything else in it. The other way round does not work: Nexorious 0.119 and earlier can't restore a backup made by a later release.

Keeping backups somewhere off the server, especially before upgrades, is the safest habit while the project is still moving quickly. `nexctl backup create --download` takes a backup and downloads it in one step; `--out PATH` picks the file, and `--out -` writes the archive to stdout.

## What a restore does

A restore first checks what it can without changing anything: that the backup file is intact (its checksums match), that it was made by a version this server can restore, and that the database role may create the schema `nexorious_restore`, where the restore records its progress. If any of that fails, the restore is refused and nothing changes.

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

Do not stop the server while a restore runs. A load cut off that way leaves the database in the state described [below](#when-a-restore-did-not-finish).

The restore needs room in the server's temporary directory (`/tmp`): it extracts the backup there and, while that is still there, stages the pre-restore backup (the database rows and a copy of the cover art and custom covers). If it has to roll back, it extracts the pre-restore backup there as well. An uploaded backup file also passes through it. Allow roughly twice the uncompressed size of a backup, plus the upload. The Helm chart limits `/tmp` to 2 GiB; raise `nexorious.tmpDir.sizeLimit` if your backups are larger.

## Restoring from the command line

`nexorious restore <archive>` restores a backup without the app. Use it when the server can't: to [go back to the previous release](upgrading.md#going-back-to-the-previous-release) after an upgrade, after a [failed migration](upgrading.md#when-a-migration-fails), after [a restore that did not finish](#when-a-restore-did-not-finish), or to fill an empty database.

It does what a restore from the app does, with these differences:

- It leaves the database at the backup's schema version. The next start of Nexorious offers the migrations after it, or, if you start the release the backup was made by, runs on it as it is.
- It takes no pre-restore backup of an empty database, or of one an earlier restore left unfinished. Otherwise it prints where the pre-restore backup is.
- It refuses while a server is running on the database, since that server's background work would write to it. Stop every server first. A server that only shows the migration page or a database error page may keep running; restart it when the restore is done.

> **Stop servers of Nexorious 0.119 and earlier yourself.** The command can't see that they are running.

Run it with the server's own settings (`DATABASE_URL`, `DB_ENCRYPTION_KEY`, `BACKUP_PATH`, `STORAGE_PATH`) and as the server's user, so it can write the cover art and the pre-restore backup.

**Docker Compose:**

```bash
docker compose stop app
docker compose run --rm app restore /app/storage/backups/<id>.tar.gz
docker compose up -d
```

**Native packages:**

```bash
sudo systemctl stop nexorious
sudo -u nexorious nexorious restore --config /etc/nexorious/nexorious.env /path/to/<id>.tar.gz
sudo systemctl start nexorious
```

**NixOS:** stop the service, then run `nexorious restore` as the `nexorious` user with the service's environment; `systemctl cat nexorious` shows the binary's path, the variables and the environment file.

**Helm:** let the `migrate` init container do it. It has the settings and the storage volume, and the old pod is gone before it starts. For a release named `nexorious`, with the chart version you are running:

```bash
helm upgrade nexorious <chart> --version <current version> --reuse-values \
  --set 'controllers.nexorious.initContainers.migrate.args={restore,/app/storage/backups/<id>.tar.gz}'
kubectl logs deploy/nexorious -c migrate -f
```

When it is done, the server starts and shows the migration page if the backup is older than the release. **Set the arguments back right away**, because every new pod would restore the backup again:

```bash
helm upgrade nexorious <chart> --version <version> --reuse-values \
  --set 'controllers.nexorious.initContainers.migrate.args={migrate}'
```

## When a restore did not finish

A restore records its progress in the database, in a table of its own, `nexorious_restore.marker`, which the restore itself never drops. If a restore failed and could not be rolled back, or the server stopped in the middle of one, the row says `restoring`: the database may be only partly loaded. Nexorious then refuses to use it until you have dealt with it, across restarts:

- The server shows a **Restore Did Not Finish** page naming the backup that was being restored and the pre-restore backup, if one was taken. `/health` reports the status `restore_failed`. Every other page and API route is refused, the migration page included.
- The server does not migrate the database and does not start background work, with or without `serve --migrate`.
- `nexorious migrate` exits with an error naming the marker. `nexorious migrate status` prints `state=restore_failed` and changes nothing.

> **On Helm, the reason is in the init container's log.** The chart runs `nexorious migrate` in its `migrate` init container. When it refuses, after a restore that did not finish or on a [PostgreSQL version Nexorious does not run on](deploying.md), the pod stays in its init phase and the server's error page is never served: look at the init container's log (`kubectl logs <pod> -c migrate`).

To recover, restore a backup with `nexorious restore` (see [Restoring from the command line](#restoring-from-the-command-line)). The page names the pre-restore backup, at `$BACKUP_PATH/<id>.tar.gz`; any other backup works too. If the command fails or is cut off, run it again. Restart the server afterwards.

If you know that the database is whole, you can tell Nexorious so instead. Connect to the database with your own PostgreSQL client as the role in `DATABASE_URL`, look at the row, **set the phase to `cleanup`** and restart the server:

```sql
SELECT * FROM nexorious_restore.marker;
UPDATE nexorious_restore.marker SET phase = 'cleanup';
```

Always set `cleanup`; never delete the row. On the next start, before the server reports ready, Nexorious clears whatever was in flight when the restore began: it empties the background queue and marks every Job that was still pending or running as failed with "interrupted by a restore", cancelling its unfinished items. Then it deletes the row and starts as usual, offering the migration page if the database is older than the server. After `nexorious restore` the same happens by itself.
