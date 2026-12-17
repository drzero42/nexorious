---
sidebar:
  order: 18
---

# Upgrades and versioning

Schema changes ship as migrations, applied as a step separate from the running server. On Helm, the chart's `migrate` initContainer handles this automatically on each deploy. On other deployments you apply them yourself — run `nexorious migrate`, start the server with `serve --migrate`, or let the server come up against the new schema and use the `/migrate` page it serves. So a normal upgrade is: deploy the new version, make sure migrations are applied (automatic on Helm; `nexorious migrate`, `serve --migrate`, or the `/migrate` page otherwise), done. Each run takes a [pre-migration backup](#the-pre-migration-backup) before it changes anything, the way back to the release you upgraded from. Keeping a copy off the server too is still a good habit.

A release can also stop working with your PostgreSQL server; the release notes say when (see [PostgreSQL versions](postgresql-versions.md)). It happens in one of two ways:

- **The release no longer runs on your server.** When a release raises the minimum PostgreSQL version above your server's, Nexorious shows the **PostgreSQL Version Not Supported** page instead of the regular interface. It creates nothing in the database and runs no migration, so rolling Nexorious back to the previous release restores service. Upgrade the database from there: [Upgrading PostgreSQL to a new major version](upgrading-postgresql.md).
- **The release no longer ships the client for your server.** Nexorious runs as before, but backup and restore fail, and admins see a warning banner. Rolling back helps only until the release's migrations have run: an older release is not made to run on a schema a newer one has migrated. On Helm they run with the upgrade; elsewhere they run when you apply them. After that, move the data by hand: [If you already upgraded Nexorious](upgrading-postgresql.md#if-you-already-upgraded-nexorious).

With the `.deb`/`.rpm` packages, a normal `apt upgrade` / `dnf upgrade` replaces the binary and preserves your `/etc/nexorious/nexorious.env` — the env file is a conffile (`%config(noreplace)` on rpm), so your settings and the generated `DB_ENCRYPTION_KEY` survive the upgrade, and the service is restarted only if it was already running. Removal differs by family: `apt purge` deletes `/var/lib/nexorious` **including backups** and removes the `nexorious` user (a true clean uninstall), while a plain `apt remove` and any `dnf` uninstall leave config, key, and data in place for a later reinstall (rpm keeps a modified env file as `nexorious.env.rpmsave`).

## The pre-migration backup

Before a migration run applies anything, Nexorious takes a **pre-migration backup** of the database and cover art into `BACKUP_PATH`. Every way of running migrations does: the `/migrate` page (and `nexctl setup` through it), `serve --migrate`, `nexorious migrate`, and so the Helm chart's `migrate` init container. It shows up in the backups list as **Pre-migration**.

- A run takes one only when it has something to migrate and the database is not a fresh install. Upgrading a v0.17.1 database (the adopt step) takes one.
- Every run takes its own, a retry after a failed run included.
- When several servers start at once, the one that gets to migrate takes it; the others take none.
- The migrations a restore runs on an older backup take none: the restore took its pre-restore backup.

The run reports the backup's ID and archive path in its output (the `/migrate` page's log, the output of `serve --migrate` and `nexorious migrate`, on Helm `kubectl logs <pod> -c migrate`) and in the server log:

```
Took the pre-migration backup nexorious-backup-20261214-101500-a1b2c3 at /app/storage/backups/nexorious-backup-20261214-101500-a1b2c3.tar.gz
```

If the run then fails, its error names the same backup, so you know which archive to go back to.

Nexorious keeps the 3 most recent pre-migration backups and deletes older ones each time it takes a new one; see [Backups and restore](backups.md). Download one you want to keep longer.

The backup is taken like any other (see [Backups and restore](backups.md)): it needs the `pg_dump` of your database server's major version, a writable `BACKUP_PATH`, and room in `/tmp`. On Helm the chart gives the `migrate` init container the storage volume, a writable `/tmp` and a 256 MiB memory limit for this; raise the limit if the backup is stopped for lack of memory.

`serve --migrate` and `nexorious migrate` check that `BACKUP_PATH` is writable on every run, also when there is nothing to migrate, so a path the backup could not use stops the deploy that brought it rather than the next upgrade with migrations. When the check fails, nothing is migrated and the error names the path. Skipping the backup (below) skips the check too.

On Helm, keeping backups (or cover art) on a volume of its own needs only a mount on the main container at `BACKUP_PATH` (or under `STORAGE_PATH`): the chart gives the `migrate` init container every main mount at `STORAGE_PATH`, `BACKUP_PATH` or under them, so the backup writes where the server lists backups. See the `persistence.backups` example in the chart's `values.yaml`. The chart refuses to render when the two containers set `STORAGE_PATH` or `BACKUP_PATH` differently.

### When the pre-migration backup fails

If the backup fails, nothing is migrated and the database is left as it was. The run fails with the reason, for example no `pg_dump` for your server's PostgreSQL version, a `BACKUP_PATH` that cannot be written, or a full disk, and reports it the way a failed migration is reported: the `/migrate` page shows it, and `serve --migrate` and `nexorious migrate` exit with an error (on Helm the pod stays in its init phase). Fix the cause and run the migrations again.

If you cannot get the backup to work and have taken one of your own, you can skip it: set `SKIP_PRE_MIGRATION_BACKUP=true` (every way of running migrations; only the exact value `true` counts), or run `nexorious migrate --skip-backup` for that one run. A run that skips the backup logs a warning every time.

> **Warning:** a migration run without its backup has no way back except a backup you made yourself. Unset `SKIP_PRE_MIGRATION_BACKUP` again once the migration is done.

### Going back to the previous release

A pre-migration backup holds the database as the release you upgraded from left it. It cannot be restored from the app:

- the release that took it would run the same migrations again right after the restore, as it does for any older backup;
- the previous release only serves the migration page on the newer schema.

So go back by hand, with the previous release:

1. Find the backup: the ID the run reported (see above), or the newest **Pre-migration** backup in `$BACKUP_PATH`.
2. Deploy the previous release. On Helm, turn its `migrate` init container off while you do this, as described below.
3. Load the backup by hand from the previous release's container or host, as in [Loading a backup after a failed migration](#loading-a-backup-after-a-failed-migration).
4. Restart the server. It finds its own schema and runs as before. On Helm, turn the init container back on.

The previous release does not know the pre-migration type: its backups list shows these backups with the raw type `pre_migration`, and its own retention counts them like your own backups.

## When a migration fails

A migration that fails leaves nothing behind: its changes and its entry in the `bun_migrations` table are committed together or not at all. Fix the cause the error names, then run the migrations again (**Retry** on the `/migrate` page, `nexorious migrate`, or a restart with `serve --migrate`); the run starts again at the migration that failed. The same goes for a run that was stopped: `nexorious migrate` and `serve --migrate` stop the migration in flight on Ctrl-C or SIGTERM, report that the run was interrupted, and exit with an error. If the database does not answer within 5 seconds, they exit anyway. A migration may take longer than ordinary queries are allowed to, so a slow one is not cut off.

### Another migration run is in progress

Only one migration run works on a database at a time. A run holds a PostgreSQL advisory lock for as long as it lasts, and a second run that starts meanwhile fails with `another migration run is in progress` (on the `/migrate` page it stays failed until you click **Retry**). The lock belongs to the run's database session, so it goes away with the process: a run that was killed, or whose machine died, leaves nothing to clean up. A session whose client vanished without closing the connection (a lost node, a cut network) is ended by PostgreSQL within about a minute.

A run that loses its session while it works (a firewall dropping an idle connection, PostgreSQL's `idle_session_timeout`, an administrator ending it) stops, like an interrupted run, and reports that it lost the migration lock. Run the migrations again.

If a run reports that another is in progress and you don't know of one, find the session that holds the lock:

```sql
SELECT a.pid, a.application_name, a.client_addr, a.backend_start, a.state
FROM pg_locks l JOIN pg_stat_activity a USING (pid)
WHERE l.locktype = 'advisory' AND l.classid = 1357 AND l.objid = 1641 AND l.objsubid = 2;
```

(`classid` and `objid` are the lock's two keys; `objsubid = 2` marks an advisory lock taken with two keys.) Its `application_name` starts with `nexorious-migrate-`. If the run it belongs to is really gone, end it with `SELECT pg_terminate_backend(<pid>);`, which frees the lock.

Earlier releases kept the lock as a row in the `bun_migration_locks` table, which a killed run left behind. A run removes such a row and logs a warning that an earlier run did not finish cleanly; with an earlier release, a migration recorded as applied may then be missing (see below).

### A database left with false migration entries

Earlier releases recorded a migration that failed in `bun_migrations` as applied anyway; the next run skipped it and carried on with the next one. A database that went through such a run can carry entries for migrations whose changes are missing. Nexorious cannot tell those entries from real ones. Signs are a migration that failed and was then skipped, or a later error about a table or column that does not exist.

- **Load the backup taken before the upgrade** (the run's [pre-migration backup](#the-pre-migration-backup)). This is the repair to start with, and the only safe one after more than one run: every further run recorded one more migration, and on Helm the `migrate` init container runs again on its own, so several entries can be false while a later migration that does not depend on them was really applied. See [Loading a backup after a failed migration](#loading-a-backup-after-a-failed-migration).
- **Exactly one run failed and nothing ran since, with an SQL error naming the migration** (`20261201000001: up: ERROR: ...`): the migration was rolled back as a whole, so its entry is false. Delete it and run again:

  ```sql
  DELETE FROM bun_migrations WHERE name = '20261201000001';
  ```

- **That one run failed with `i/o timeout`, `context canceled` or a connection error:** the entry is probably true. PostgreSQL finishes a migration and commits it after the client gives up. Deleting the entry would run a committed migration again. Check whether the migration's changes are in the database before touching the entry (the migration files are in `internal/db/migrations/` in the source), or load the backup.
- **The first migration (the baseline) failed on an empty database:** drop and recreate the database, then run again.
- **More than one run and no backup:** there is no general repair. Which entries are false can only be found by checking each recorded migration's changes against the schema.

### Loading a backup after a failed migration

The server only serves the migration page in this state, so a backup cannot be restored from the app. Load it by hand. Take the backup from `$BACKUP_PATH/<id>.tar.gz` (the automatic and pre-migration backups live there; a run that failed names its pre-migration backup in its error) or any copy you kept. The archive holds a directory named after the backup, with `database.sql` and `cover_art/` in it:

```sh
mkdir /tmp/recover && tar -xzf "$BACKUP_PATH/<id>.tar.gz" -C /tmp/recover
psql "$DATABASE_URL" -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
psql "$DATABASE_URL" --single-transaction -v ON_ERROR_STOP=1 -f /tmp/recover/<id>/database.sql
```

Then copy `/tmp/recover/<id>/cover_art/` over `$STORAGE_PATH/cover_art/` and start the server, which offers the migration page. Unlike [a restore that did not finish](backups.md#when-a-restore-did-not-finish), there is no restore marker to set.

Background work that was queued or running when the backup was taken is picked up again: on start, every Job that was pending or running is put back to work and starts over from the beginning. An import whose uploaded file is gone fails with that reason. (A restore from the app cancels such work instead.)

**On Helm** the failing `migrate` init container keeps the pod from starting, so there is no container to run the commands in. Turn the init container off for the repair. The commands are for a release named `nexorious`; `kubectl get deployments,pods` shows the names in yours:

```sh
helm upgrade nexorious <chart> --reuse-values --set controllers.nexorious.initContainers.migrate.enabled=false
kubectl exec -it deploy/nexorious -- sh
```

The main container then starts and serves the migration page; it has `psql`, `tar`, the storage volume and `BACKUP_PATH`. While the load runs:

- don't start a run from the migration page until the load is done;
- if the chart is configured with the `nexorious.db*From` values, `DATABASE_URL` is not set in the container; connect with the separate settings instead: `PGPASSWORD="$DB_PASSWORD" psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME"`;
- `/tmp` is limited to `nexorious.tmpDir.sizeLimit` (2Gi by default); raise it if the unpacked backup does not fit.

Afterwards turn the init container back on (`--set controllers.nexorious.initContainers.migrate.enabled=true`), which runs the migrations on the next rollout.

## Upgrading to v0.90.0+ (the migration squash)

v0.90.0 collapses the early migration history into a single baseline. To upgrade
safely you must first be on **v0.17.1** with its schema fully migrated, then move
to v0.90.0 or any later version. On a fully-migrated v0.17.1 database the migrator
**adopts** the existing schema in place — it rewrites the migration history to the
baseline and applies anything newer, with **zero data loss** (collections, pools,
users, API keys, sync connections and credentials, notification channels and
subscriptions, and settings are all preserved).

If the database is older than v0.17.1, partially migrated, or otherwise in an
unrecognized state, the upgrade is **refused** rather than risking corruption:
- The web `/migrate` page shows a refusal with these instructions instead of a run button.
- `nexorious migrate` and `serve --migrate` exit non-zero (so a Helm `migrate`
  initContainer fails loudly rather than starting against a broken schema).

To recover a refused database, first upgrade it to v0.17.1 and let it migrate
fully, then upgrade to v0.90.0+. If it's in an inconsistent state and can't reach
v0.17.1, use the export/import fallback: export each user's collection (JSON
export from Import / Export), start fresh with an empty database on v0.90.0+, and
import. Export preserves **games** (status, rating, loved/wishlisted, notes,
platforms, tags) and **pools** (filters + members). After a fresh install + import
you must redo: users & passwords (re-run setup), API keys (re-mint), sync
connections / storefront credentials (`sync connect`), notification channels &
subscriptions, user settings (deal-region, etc.), the backup schedule, and sync
state / external-game match history (rebuilt by re-running syncs).

**The one big caveat is the 1.0.0 release.** The first stable release will be a deliberate clean break with **no automatic upgrade path** from the pre-1.0 versions. To move onto 1.0.0 you'll export each user's collection (JSON export from Import / Export), start fresh with an empty database, and import again. Until 1.0.0 lands, keep this in mind and don't treat a pre-1.0 instance as permanent storage — keep exports of anything you'd be sad to re-enter.
