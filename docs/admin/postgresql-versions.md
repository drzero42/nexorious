---
sidebar:
  order: 2
---

# PostgreSQL versions

Two separate things decide whether a PostgreSQL server works with Nexorious: whether Nexorious runs on it, and whether your deployment can back it up and restore it.

**Which servers Nexorious runs on.** PostgreSQL 15 or newer, on every deployment. Nexorious does not start on PostgreSQL 14 or older.

On an older server Nexorious creates nothing in the database, with or without `serve --migrate`. The server shows a **PostgreSQL Version Not Supported** page naming the server's version, and `/health` reports the status `db_version_unsupported`. `nexorious migrate` exits with an error naming the version, which on Helm keeps the pod in its init phase (see [When a restore did not finish](backups.md#when-a-restore-did-not-finish) for where to look). `nexorious migrate status` prints `state=db_version_unsupported` and the version, and changes nothing. Upgrade the database server to PostgreSQL 15 or newer; a running server notices within seconds, without a restart, and then offers the migration page. A server started with `serve --migrate` does not migrate at that point: run the migrations from the page, or restart it.

A database that an earlier Nexorious release tried to migrate on PostgreSQL 14 or older may be left with its first migration recorded as applied although none of its tables exist. Upgrade the server first, then drop and recreate the database; see [A database left with false migration entries](upgrading.md#a-database-left-with-false-migration-entries).

**Which servers each deployment can back up and restore.** [Backup and restore](backups.md) run `pg_dump` and `psql`, and Nexorious only ever uses the ones of the database server's own major version: a newer `pg_dump` may write a backup the server can't load, and an older one refuses to dump a newer server. Nexorious reads the server's version before every backup and restore, so a server upgraded while Nexorious runs is matched again. Which client versions are available depends on the deployment:

| Deployment | Runs on | Backup and restore work on |
|---|---|---|
| Container image (Docker Compose, Helm with the bundled database or CloudNativePG, or any container runtime against an external database) | 15 and newer | 17, 18 and 19: the clients the image's Alpine release packages. The list changes when the image moves to a new Alpine release. On 15 or 16 Nexorious runs, but backup and restore fail. |
| NixOS module / Nix package | 15 and newer | The version the package is built with: 19 by default, or the one you choose (see [NixOS](nixos.md)). The module matches it to its own server. |
| Native packages (`.deb`/`.rpm`) | 15 and newer | Any server whose matching client you install. |
| Single binary | 15 and newer | Any server whose matching client you install. |

The databases the Docker Compose file, the Helm chart (bundled or CloudNativePG) and the NixOS module bring along start on PostgreSQL 19 on a new install. An existing database stays on its version; see **Who upgrades the database** below.

**Either list can change with any release.** A release can raise the minimum version Nexorious runs on, and the container image stops shipping the client of an older version when it moves to a new Alpine release. The release notes say when either list changes; the app gives no warning in advance. What you see when it happens, and what to do: [Upgrades and versioning](upgrading.md).

**Who upgrades the database.** The major version of your database is yours to change: a Nexorious release never upgrades it. An existing database stays on its version until you upgrade it, also when a release moves the version a bundled database starts with on a new install.

| Deployment | Who upgrades PostgreSQL to a new major version |
|---|---|
| Docker Compose (the bundled `db` service) | You |
| Helm, bundled StatefulSet | You |
| Helm, CloudNativePG | You, by setting `cnpg.imageName` to an image of a newer major version on the same Debian release; the CloudNativePG operator then upgrades the database. A chart upgrade keeps the image your cluster runs on; with Argo CD or `helm template`, set `cnpg.imageName` yourself (see [the chart README](../../deploy/helm/README.md#the-postgresql-image)). |
| NixOS module | You, by setting `services.postgresql.package` |
| External database, native packages, single binary | You |

How: [Upgrading PostgreSQL to a new major version](upgrading-postgresql.md).

Without a client of the server's major version, backup and restore fail, and with them the safety backup a restore takes first. A manual backup or restore answers with an error naming the server's version, the client it needs and the clients found; a scheduled backup fails with a notification, once for each missed scheduled time; and admins see a warning banner in the app until it's fixed. To get back to a working state, install the matching client, or move the server to a version your deployment ships a client for. A database upgraded to a newer major version can't be moved back to an older one.

**Client tools on native-package and single-binary installs.** Install the PostgreSQL client package of your server's major version: `postgresql-client-NN` on Debian/Ubuntu (from the distribution or the [PostgreSQL apt repository](https://wiki.postgresql.org/wiki/Apt)), `postgresqlNN` on RHEL/Fedora/Rocky. Nexorious looks for `pg_dump` and `psql` in these places, in order, and uses the first pair of each major version it finds:

1. the directories in `PG_CLIENT_PATH`, separated by `:` like `PATH`; optional, for clients installed somewhere else,
2. the usual install locations: `/usr/libexec/postgresqlNN` (Alpine), `/usr/lib/postgresql/NN/bin` (Debian/Ubuntu), `/usr/pgsql-NN/bin` (the PostgreSQL project's rpms),
3. `PATH`.

A directory counts only when it holds both `pg_dump` and `psql` of the same major version. The startup log lists the clients found and whether one matches the server. When none matches, Nexorious looks again (at most once a minute), so a client installed while it runs is picked up without a restart.

A restore also needs a `psql` with the `\restrict` command, which keeps commands hidden in a backup file from running (see [Backups and restore](backups.md)): PostgreSQL 18 or newer, or 17.6, 16.10 or 15.14 or later in their major versions. A matching client older than that counts as missing.

**Backups made by a newer `pg_dump`.** A backup records the `pg_dump` that wrote it. PostgreSQL does not promise that a backup made by a newer major version than the server loads into it, but it often does, so Nexorious tries. If the load fails, nothing is lost: a restore runs as one transaction, and Nexorious then rolls back to the pre-restore backup, or leaves the database empty for a restore during setup. The error names both versions: restore that backup into a server of the backup's major version or newer. Backups an earlier Nexorious container image took from a PostgreSQL 16 or 17 server were written by `pg_dump` 18: restoring one into the server it came from may fail, while restoring it into a PostgreSQL 18 or newer server works. On a 17 server, take a fresh backup after upgrading Nexorious. The container image can no longer back up a 16 server, so upgrade it to PostgreSQL 17 or newer.

**What CI tests.** The test suite runs against one PostgreSQL version: the newest client the container image ships, PostgreSQL 19 today.
