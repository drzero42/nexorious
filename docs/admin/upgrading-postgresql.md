---
sidebar:
  order: 19
---

# Upgrading PostgreSQL to a new major version

A PostgreSQL server can't open the data of an older major version. So the upgrade is: take a backup in Nexorious, start a fresh database on the new version, and restore the backup into it. The old database stays where it is until you remove it, so the way back is the old database with the Nexorious release that ran on it. On the CloudNativePG option the operator upgrades the database instead; see [On CloudNativePG](#on-cloudnativepg) below.

Changing only the version of a bundled database does not upgrade it. The new PostgreSQL finds the old version's data and refuses to start; the data is untouched. On Compose the database container exits, and on Helm its pod crash-loops. Set the version back to start the old database again.

Before you start:

- Pick a version Nexorious runs on and your deployment can back up and restore (see [PostgreSQL versions](postgresql-versions.md)).
- Take the backup while Nexorious still runs on the old server and has its client: before upgrading Nexorious to a release that no longer runs on that server or no longer ships its client. If you have already upgraded, see [If you already upgraded Nexorious](#if-you-already-upgraded-nexorious).
- Pick a quiet moment. Changes made after the backup are lost.
- Log `nexctl` in as an admin (`nexctl account login`), or use **Backups** in the admin section.
- Keep `DB_ENCRYPTION_KEY` exactly as it is. The stored sync credentials in the backup are encrypted with it.

Every path below starts by taking the backup:

```bash
nexctl backup create
```

It's saved on the Nexorious storage volume, which the upgrade leaves alone. To keep a copy elsewhere as well, run `nexctl backup download <id>` with the id it printed.

## On Docker Compose

1. Take the backup, then stop the stack: `docker compose down`.
2. In `docker-compose.yml`, give the `db` service the new version's image and a new volume, and add that volume to the list at the end. Keep the `postgres_data` entry: it's your old database.

   ```yaml
   services:
     db:
       image: docker.io/postgres:19-alpine
       volumes:
         - postgres_data_19:/var/lib/postgresql
   # ...
   volumes:
     postgres_data:
     postgres_data_19:
     nexorious_storage:
   ```

3. `docker compose up -d`. The `db-role` service sets up the app's role in the new database, and Nexorious shows the migration page. Apply the migrations there, or with `docker compose run --rm app migrate`; Nexorious then shows the setup screen.
4. Restore the backup from the setup screen, or with `nexctl` (which applies pending migrations itself):

   ```bash
   nexctl setup backups --url https://nexorious.example.com
   nexctl setup restore <filename> --url https://nexorious.example.com
   ```

   The filename is the backup id plus `.tar.gz`. When the restore is done, log in with your usual account.

5. Once you're happy with the new database, remove the old one: delete the `postgres_data` entry and its volume (`docker volume ls` shows its full name, which starts with the Compose project name).

**Going back:** `docker compose down`, set the image and the volume back to the old ones, and `docker compose up -d`.

## On the Helm StatefulSet

The new version keeps its data in a directory of its own on the same volume, next to the old one. The volume needs room for both (`persistence.postgresql-data.size`, 8Gi by default). The commands below are for a release named `nexorious`; `kubectl get deployments,pods` shows the names in yours.

1. Take the backup.
2. Add these values and run `helm upgrade`:

   ```yaml
   controllers:
     postgresql:
       containers:
         main:
           image:
             tag: 19-alpine
           env:
             PGDATA: /var/lib/postgresql/data/pgdata-19
   ```

   Only the database pod restarts. Nexorious keeps running and reports the database as unavailable: the app's role doesn't exist in the new database yet.

3. Restart Nexorious, so its init containers set up the role and apply the migrations:

   ```bash
   kubectl rollout restart deployment/nexorious
   ```

   Nexorious then shows the setup screen.

4. Restore the backup from the setup screen, or with `nexctl setup backups` and `nexctl setup restore <filename>` as for Compose.
5. Once you're happy with the new database, delete the old data directory:

   ```bash
   kubectl exec nexorious-postgresql-0 -- rm -rf /var/lib/postgresql/data/pgdata
   ```

   For the next major version, use a new directory again (`pgdata-20`), and delete `pgdata-19` once it has worked.

**Going back:** set the tag and `PGDATA` back to the old ones, or `helm rollback` to the revision before step 2. The database restarts on the old data, and Nexorious reconnects by itself within a few seconds.

## On NixOS

NixOS keeps each major version's data in a directory of its own, `/var/lib/postgresql/<version>`.

If PostgreSQL refuses to start after a Nexorious release moved the module's default (see [NixOS](nixos.md)), set `services.postgresql.package` to the version the log names and rebuild first, so Nexorious runs on the old database again and can take the backup.

1. Take the backup.
2. Set the new version and rebuild:

   ```nix
   services.postgresql.package = pkgs.postgresql_19;
   ```

   PostgreSQL starts a new, empty cluster, and the module creates the database and its role in it. Backup and restore follow the new server's version by themselves, unless you set `database.clientPackage`: then set it to the new version too. Nexorious shows the migration page.

3. Apply the migrations, then restore the backup from the setup screen or with `nexctl setup restore <filename>`, as for Compose.
4. Once you're happy with the new database, delete the old directory, e.g. `/var/lib/postgresql/18`.

**Going back:** set `services.postgresql.package` back to the old version and rebuild.

## On CloudNativePG

Take the backup, then set `cnpg.imageName` to an image of the new major version and run `helm upgrade`; for example from `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie` to `ghcr.io/cloudnative-pg/postgresql:19-standard-trixie`. The operator stops the database, upgrades it in place, and starts it on the new version, so the database is down while it works. There is no way back to the old version afterwards.

- It works only between images on the same Debian release (`trixie` above).
- An install still on the old `ghcr.io/cloudnative-pg/postgresql:18` image, the chart's default before `18-standard-trixie`, is on Debian bullseye and takes two steps: set `cnpg.imageName` to `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie` first, which restarts the cluster on the new image without a major upgrade, and change to the new major version once it runs there. A direct step from `:18` fails, and the database stays stopped, with its data untouched, until you set the image to `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie`, which also completes the first step.
- A failed upgrade doesn't show on the `Cluster`, whose phase stays at "Upgrading Postgres major version" as if it were still working: the major-upgrade Job shows `Failed`. Set the image back to recover. The chart README's [Upgrading PostgreSQL to 19](../../deploy/helm/README.md#upgrading-postgresql-to-19) has the commands.
- The version must be one your CloudNativePG operator release supports (its release notes list them; PostgreSQL 19 needs 1.30.3, 1.31.0 or newer), and one the Nexorious image has a client for (see [PostgreSQL versions](postgresql-versions.md)).
- If you use CloudNativePG's own backups, change their `serverName` with the image and take a new base backup after the upgrade: backups and WAL from before it can't be used for point-in-time recovery on the new version.
- See CloudNativePG's own documentation: [PostgreSQL upgrades](https://cloudnative-pg.io/docs/current/postgres_upgrades/).

## On an external database

Upgrade it with your own tools, such as `pg_upgrade` or your provider's upgrade. You can also take the path above: back up in Nexorious, create a fresh database on the new version with a role that owns it (see [Database role](database-role.md)), and restore from the setup screen. That needs the client of the old version for the backup and of the new one for the restore.

## What the upgrade doesn't carry over

A backup holds Nexorious's data, not the database server's. On the new server, redo:

- **The superuser's password**, if you changed or cleared it as described in [Database role](database-role.md). The new database's `nexorious` superuser starts with `POSTGRES_PASSWORD` again.
- **Server settings** you made on the old server, with `ALTER SYSTEM` or in its `postgresql.conf`. Settings in your NixOS configuration carry over.

## If you already upgraded Nexorious

The way out depends on how the release stopped working with your server (see [Upgrades and versioning](upgrading.md)):

- **The PostgreSQL Version Not Supported page:** roll Nexorious back to the previous release, take the backup there, and upgrade the database as above before upgrading Nexorious again.
- **Backups fail because the release has no client for your server:** while the release's migrations haven't run, do the same. Once they have, move the data by hand instead: `pg_dump` in the old database container, which always has the tools of its own version, loaded with `psql` into the fresh database. Cover art stays on the storage volume. The steps below are for the bundled Compose and Helm databases; the NixOS module's client follows its server, and with an external database you use your own tools.

**By hand on Docker Compose:**

1. Stop Nexorious and dump the database from the old container:

   ```bash
   docker compose stop app
   docker compose exec -T db pg_dump -U nexorious_app -d nexorious --no-owner --no-acl \
     --exclude-table-data=public.river_job --exclude-table-data=public.river_leader \
     --exclude-schema=nexorious_restore > nexorious.sql
   ```

2. `docker compose down`, and change the image and the volume as in step 2 of [On Docker Compose](#on-docker-compose) above.
3. Start only the database and the role setup, and load the dump:

   ```bash
   docker compose up -d db db-role
   docker compose exec -T db psql -U nexorious_app -d nexorious \
     --single-transaction -v ON_ERROR_STOP=1 -q < nexorious.sql
   ```

4. `docker compose up -d`. Nexorious starts on the loaded database.

**By hand on the Helm StatefulSet** (release `nexorious`):

1. Dump the database from the old pod:

   ```bash
   kubectl exec nexorious-postgresql-0 -- pg_dump -U nexorious_app -d nexorious --no-owner --no-acl \
     --exclude-table-data=public.river_job --exclude-table-data=public.river_leader \
     --exclude-schema=nexorious_restore > nexorious.sql
   ```

2. Add the values from step 2 of [On the Helm StatefulSet](#on-the-helm-statefulset) above, turn off the `migrate` init container so it doesn't migrate the empty database, and run `helm upgrade`:

   ```yaml
   controllers:
     nexorious:
       initContainers:
         migrate:
           enabled: false
   ```

   Nexorious restarts, sets up its role in the new database and shows the migration page. Don't run the migrations from it.

3. Once the migration page shows, load the dump. Nexorious has already created its migration bookkeeping tables in the empty database, so drop the schema first:

   ```bash
   kubectl exec nexorious-postgresql-0 -- psql -U nexorious_app -d nexorious \
     -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
   kubectl exec -i nexorious-postgresql-0 -- psql -U nexorious_app -d nexorious \
     --single-transaction -v ON_ERROR_STOP=1 -q < nexorious.sql
   ```

4. Turn the `migrate` init container back on (`enabled: true`) and run `helm upgrade`. Nexorious restarts on the loaded database.
